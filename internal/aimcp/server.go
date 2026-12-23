// SPDX-License-Identifier: GPL-3.0-only

// Package aimcp exposes the local player archive over MCP stdio. It does
// not start the desktop, load a login session or accept a database path.
package aimcp

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"unicode/utf8"
)

type object map[string]any

const modernVersion = "2026-07-28"

var legacyVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

type session struct {
	dir         string
	initialized bool
}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

// Serve processes one bounded UTF-8 JSON-RPC message per line until EOF.
// No other output is allowed on the protocol stream.
func Serve(dir string, in io.Reader, out io.Writer) error {
	s := session{dir: dir}
	input := bufio.NewScanner(in)
	input.Buffer(nil, 64<<10)
	enc := json.NewEncoder(out)
	for input.Scan() {
		if reply := s.handle(input.Bytes()); reply != nil {
			if err := enc.Encode(reply); err != nil {
				return err
			}
		}
	}
	if errors.Is(input.Err(), bufio.ErrTooLong) {
		return enc.Encode(failure(nil, -32600, "请求过长"))
	}
	return input.Err()
}

func failure(id json.RawMessage, code int, message string) object {
	return object{"jsonrpc": "2.0", "id": id, "error": object{"code": code, "message": message}}
}

func (s *session) handle(line []byte) object {
	var req request
	if !utf8.Valid(line) || !json.Valid(line) {
		return failure(nil, -32700, "JSON 格式错误")
	}
	if json.Unmarshal(line, &req) != nil || req.JSONRPC != "2.0" || req.Method == "" {
		return failure(nil, -32600, "无效的 JSON-RPC 请求")
	}
	if len(req.ID) == 0 {
		return nil // Notifications, including notifications/initialized.
	}
	if _, err := strconv.ParseInt(string(req.ID), 10, 64); len(req.ID) > 1024 || (err != nil && req.ID[0] != '"') {
		return failure(nil, -32600, "无效的请求编号")
	}
	var p struct {
		Protocol string `json:"protocolVersion"`
		Meta     struct {
			Version string `json:"io.modelcontextprotocol/protocolVersion"`
		} `json:"_meta"`
		Name      string `json:"name"`
		Arguments object `json:"arguments"`
	}
	if len(req.Params) > 0 && json.Unmarshal(req.Params, &p) != nil {
		return failure(req.ID, -32602, "请求参数错误")
	}
	info := object{"name": "ow-cn-stats-tool", "version": "0.6.3.2"}
	capabilities := object{"tools": object{}}
	modern := p.Meta.Version != ""
	if modern && p.Meta.Version != modernVersion {
		reply := failure(req.ID, -32022, "不支持此协议版本")
		reply["error"].(object)["data"] = object{"supported": []string{modernVersion}, "requested": p.Meta.Version}
		return reply
	}
	var result object
	switch req.Method {
	case "initialize":
		if !slices.Contains(legacyVersions, p.Protocol) {
			p.Protocol = legacyVersions[0]
		}
		s.initialized = true
		result = object{"protocolVersion": p.Protocol, "capabilities": capabilities, "serverInfo": info}
	case "server/discover":
		modern = true
		result = object{"supportedVersions": []string{modernVersion}, "capabilities": capabilities,
			"_meta": object{"io.modelcontextprotocol/serverInfo": info}}
	case "ping":
		result = object{}
	case "tools/list", "tools/call":
		if !modern && !s.initialized {
			return failure(req.ID, -32002, "请先初始化连接")
		}
		if req.Method == "tools/list" {
			result = object{"tools": tools}
		} else {
			if p.Name != "search_players" && p.Name != "read_matches" {
				return failure(req.ID, -32602, "未知的工具")
			}
			result = s.call(p.Name, p.Arguments)
		}
	default:
		return failure(req.ID, -32601, "未知的方法")
	}
	if modern {
		result["resultType"] = "complete"
	}
	return object{"jsonrpc": "2.0", "id": req.ID, "result": result}
}
