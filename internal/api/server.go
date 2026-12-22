// Package api handles local desktop requests and the loopback HTTP adapter.
package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"ow-cn-stats-tool/internal/auth"
	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/resolver"
	"ow-cn-stats-tool/internal/store"
	"strings"
	"time"
)

type input struct {
	Name     string
	ID       string
	Role     string
	Token    string
	Note     string
	Favorite bool
	Mode     string
	Season   string
	Page     int
	Match    string
	Refresh  bool
	Self     bool
	Confirm  bool
	Action   string
	Settings config.Settings
}

// Input is shared by the native desktop client and the HTTP adapter.
type Input = input

// Call runs an in-process request with the same deadline as an HTTP request.
func (s *Server) Call(ctx context.Context, route string, p Input) (any, error) {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	return s.route(ctx, route, p)
}

func (s *Server) Handler(origin, secret string, assets fs.FS) http.Handler {
	static := http.FileServerFS(assets)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", "default-src 'self'; object-src 'none'; img-src 'self' data: https://ld5picproxy.ds.163.com https://img.166.net https://d15f34w2p8l1cc.cloudfront.net; style-src 'self'; script-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'; connect-src 'self'")
		if "http://"+r.Host != origin {
			http.Error(w, "Forbidden", 403)
			return
		}
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			if assets == nil || (r.Method != "GET" && r.Method != "HEAD") {
				http.NotFound(w, r)
				return
			}
			h.Set("Cache-Control", "public, max-age=3600")
			static.ServeHTTP(w, r)
			return
		}
		h.Set("Cache-Control", "no-store")
		h.Set("Content-Type", "application/json; charset=utf-8")
		if r.Method != "POST" {
			failure(w, 405, "仅支持本机操作")
			return
		}
		if secret == "" || subtle.ConstantTimeCompare([]byte(r.Header.Get("X-App-Token")), []byte(secret)) != 1 {
			failure(w, 401, "请重新打开程序")
			return
		}
		if r.Header.Get("Origin") != origin || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
			failure(w, 403, "无效来源")
			return
		}
		typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if typ != "application/json" {
			failure(w, 415, "需要 JSON")
			return
		}
		var p input
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32768))
		dec.DisallowUnknownFields()
		if dec.Decode(&p) != nil || dec.Decode(&struct{}{}) != io.EOF {
			failure(w, 400, "请求格式错误")
			return
		}
		route := strings.TrimPrefix(r.URL.Path, "/api/")
		data, e := s.Call(r.Context(), route, p)
		if e != nil {
			code := 422
			switch {
			case errors.Is(e, dashen.ErrNetwork):
				code = 503
			case errors.Is(e, dashen.ErrBusy):
				code = 429
			case errors.Is(e, errLocal), errors.Is(e, errArchiveUnavailable), errors.Is(e, errArchiveWrite), errors.Is(e, errArchiveRead):
				code = 500
			case errors.Is(e, errChanged), errors.Is(e, errArchiveChanged):
				code = 409
			case errors.Is(e, dashen.ErrPrivate), errors.Is(e, dashen.ErrActivity):
				code = 403
			}
			failure(w, code, e.Error())
			return
		}
		json.NewEncoder(w).Encode(data)
	})
}
func failure(w http.ResponseWriter, code int, reason string) {
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": reason})
}

func (s *Server) route(ctx context.Context, route string, p input) (any, error) {
	if !dashen.ValidSeason(p.Season) {
		return nil, errInput
	}
	switch route {
	case "archives", "archive-read", "archive-delete", "archives-clear":
		return s.archives.local(ctx, route, p)
	case "logs":
		return s.Log.Status(), nil
	case "logs-export":
		file, e := s.Log.Export()
		if e != nil {
			return nil, errLocal
		}
		return map[string]string{"path": file}, nil
	case "logs-clear":
		if !p.Confirm {
			return nil, errInput
		}
		if err := s.Log.Clear(); err != nil {
			return nil, err
		}
		return s.Log.Status(), nil
	case "status":
		return s.Session(), nil
	case "library":
		return s.library()
	case "login":
		c, e := auth.Parse(p.Role, p.Token)
		if e != nil {
			s.Log.Record("manual", "invalid", 0, 0, 0)
			return nil, e
		}
		s.Log.Record("manual", "ok", 0, 0, 0)
		if e = s.Login(ctx, s.BeginLogin(), c); e != nil {
			return nil, e
		}
		return s.Session(), nil
	case "logout":
		if e := s.logout(); e != nil {
			return nil, e
		}
		s.Event("logout")
		return s.Session(), nil
	case "settings":
		if e := s.setPrefs(ctx, p.Settings); e != nil {
			return nil, e
		}
		return s.Settings(), nil
	case "window":
		switch p.Action {
		case "mini", "main", "pin", "hide", "minimize", "maximize", "close",
			"drag", "resize", "nw", "n", "ne", "w", "e", "sw", "s", "se",
			"login", "cancel-login", "qr-refresh", "check-roles", "exit", "ready", "light", "dark":
			return true, s.command(ctx, p.Action, s.Settings())
		}
		return nil, errInput
	case "suggest":
		q, e := resolver.Parse(p.Name)
		if e != nil {
			return nil, e
		}
		var candidates []store.Player
		if len(q.Tags) > 0 {
			for _, name := range q.Tags {
				candidates = append(candidates, store.Player{Name: name})
			}
		} else {
			candidates, e = s.db.Find(q.Local)
			if e != nil {
				return nil, errLocal
			}
		}
		return candidates, nil
	case "annotate":
		if p.ID == "" {
			return nil, errInput
		}
		if e := s.db.Annotate(p.ID, p.Note, p.Favorite); e != nil {
			return nil, errors.New("请检查所选玩家，备注最多 64 个字")
		}
		return s.library()
	case "history":
		if s.db.ClearHistory(p.ID) != nil {
			return nil, errLocal
		}
		return s.library()
	case "clear":
		if !p.Confirm {
			return nil, errInput
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.db.ClearAll() != nil {
			return nil, errLocal
		}
		s.indexGeneration++
		return s.library()
	case "check", "profile", "matches", "match-row", "detail":
		return s.online(ctx, route, p)
	}
	return nil, errInput
}

func (s *Server) online(ctx context.Context, route string, p input) (any, error) {
	s.mu.Lock()
	client, generation := s.client, s.indexGeneration
	archiveStamp := s.archives.stamp(ctx)
	ownName, owner := s.name, s.owner
	s.mu.Unlock()
	if client == nil {
		return nil, errors.New("请先登录网易大神")
	}
	var err error
	var result any
	var remember []store.Player
	var checkedName string
	switch route {
	case "check":
		checkedName, err = client.Validate(ctx)
	case "profile":
		if p.Self {
			p.Name = ownName
		} else if p.ID != "" {
			v, e := s.db.Get(p.ID)
			if e != nil {
				return nil, dashen.ErrPlayer
			}
			p.Name = v.Name
		} else {
			q, e := resolver.Parse(p.Name)
			if e != nil {
				return nil, e
			}
			if len(q.Tags) != 1 {
				return nil, errors.New("请选择一个完整战网名")
			}
			p.Name = q.Tags[0]
			p.ID = s.db.ExactID(p.Name)
		}
		var profile dashen.Profile
		if p.Self || owner != "" && p.ID == owner || ownName != "" && strings.EqualFold(p.Name, ownName) {
			p.Self = true
			profile, err = client.SelfForSeason(ctx, p.Season, p.Refresh)
		} else {
			if p.ID != "" && owner != "" && !client.HasPlayer(p.ID) {
				if match := s.db.SharedMatch(owner, p.ID); match != "" {
					_, err = client.Detail(ctx, owner, match, false)
					if err == dashen.ErrEmpty || err == dashen.ErrPrivate {
						err = nil
					}
				}
			}
			if err == nil {
				profile, err = client.ProfileForSeason(ctx, p.ID, p.Name, p.Season, p.Refresh)
			}
		}
		remember = []store.Player{profile.Player}
		result = &profile
	case "matches":
		result, err = client.MatchesForSeason(ctx, p.ID, p.Mode, p.Season, p.Page, p.Refresh)
	case "match-row":
		result, err = client.MatchRowForSeason(ctx, p.ID, p.Match, p.Season, p.Refresh)
	case "detail":
		var detail dashen.Detail
		detail, err = client.DetailForSeason(ctx, p.ID, p.Match, p.Season, p.Refresh)
		for _, team := range [][]dashen.Participant{detail.Team, detail.Enemy} {
			for i := range team {
				team[i].IsMe = owner != "" && team[i].ID == owner
				remember = append(remember, team[i].Player)
			}
		}
		result = detail
	}
	// No stale response is allowed to repopulate the index after logout or a session change.
	s.mu.Lock()
	if client != s.client || generation != s.indexGeneration || ctx.Err() != nil {
		s.mu.Unlock()
		return nil, errChanged
	}
	if err == dashen.ErrExpired {
		s.Log.Record("session-lost", "expired", 0, 0, 0)
		s.revision++
		s.archives.invalidate()
		s.client = nil
		s.owner, s.previewOwner = "", ""
		s.name = ""
		s.notice = err.Error()
		if auth.Clear(s.path()) != nil {
			s.notice += "。未能删除旧凭据，请检查目录权限"
		}
	}
	if err == nil && len(remember) > 0 {
		if route == "profile" && p.Self {
			s.owner = remember[0].ID
			s.name = remember[0].Name
		}
		if route == "detail" && p.ID == owner && owner != "" {
			if s.db.RememberMatch(owner, p.Match, remember) != nil {
				err = errLocal
			}
		}
		if s.db.Remember(remember, route == "profile") != nil {
			err = errLocal
		}
		if v, ok := result.(*dashen.Profile); ok && err == nil {
			if player, e := s.db.Get(v.Player.ID); e == nil {
				v.Player = player
			}
		}
	}
	if err == nil && route == "check" && checkedName != "" {
		s.name = checkedName
	}
	// Self is a hint on the profile route only. Other requests must match
	// the actual player ID obtained from the authenticated card.
	record := err == nil && !s.prefs.DisableArchive && s.owner != "" &&
		((route == "profile" && p.Self) || (route != "profile" && route != "check" && p.ID == s.owner))
	s.mu.Unlock()
	if record {
		saved := s.archives.record(ctx, archiveStamp, p, result)
		if saved && route == "profile" {
			s.rememberPreviewOwner(ctx, archiveStamp, remember[0].ID)
		}
	}
	if err != nil {
		s.Event(route + "-failed")
		return nil, err
	}
	if rows, ok := result.([]dashen.Match); ok && len(rows) == 0 {
		s.Event("matches-empty")
	}
	if route == "check" {
		return s.Session(), nil
	}
	s.Event(route)
	return result, nil
}
