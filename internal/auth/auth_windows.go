// Package auth handles only the user's explicit report credential.
package auth

import (
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"ow-cn-stats-tool/internal/localfile"
)

type Credential struct {
	Role  string `json:"role_id"`
	Token string `json:"token"`
	Name  string `json:"nick,omitempty"`
}

var roleID = regexp.MustCompile("^[0-9]{1,20}$")
var tokenValue = regexp.MustCompile("^[!-~]+$")
var invalid = errors.New("请填写有效的角色 ID 和战绩 Token，或粘贴完整的战绩凭据 JSON")

func Parse(role, value string) (Credential, error) {
	c := Credential{Role: strings.TrimSpace(role), Token: strings.TrimSpace(value)}
	if strings.HasPrefix(c.Token, "{") {
		var j map[string]any
		dec := json.NewDecoder(strings.NewReader(c.Token))
		dec.UseNumber()
		if !json.Valid([]byte(c.Token)) || dec.Decode(&j) != nil {
			return Credential{}, invalid
		}
		for _, key := range []string{"result", "data"} {
			if sub, ok := j[key].(map[string]any); ok {
				j = sub
				break
			}
		}
		for _, k := range []string{"role_id", "roleId"} {
			switch id := j[k].(type) {
			case json.Number:
				c.Role = id.String()
			case string:
				c.Role = strings.TrimSpace(id)
			}
		}
		c.Token, _ = j["token"].(string)
		c.Name, _ = j["nick"].(string)
	}
	if !roleID.MatchString(c.Role) || strings.Trim(c.Role, "0") == "" || len(c.Token) > 8192 || !tokenValue.MatchString(c.Token) || len(c.Name) > 256 {
		return Credential{}, invalid
	}
	return c, nil
}

func protect(data []byte, encrypt bool) ([]byte, error) {
	if len(data) == 0 || len(data) > 65536 {
		return nil, invalid
	}
	in := windows.DataBlob{Size: uint32(len(data)), Data: &data[0]}
	var out windows.DataBlob
	var err error
	if encrypt {
		err = windows.CryptProtectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	} else {
		err = windows.CryptUnprotectData(&in, nil, nil, 0, nil, windows.CRYPTPROTECT_UI_FORBIDDEN, &out)
	}
	if err != nil {
		return nil, errors.New("当前 Windows 用户无法处理此凭据，请重新登录")
	}
	defer windows.LocalFree(windows.Handle(unsafe.Pointer(out.Data)))
	buf := unsafe.Slice(out.Data, out.Size)
	defer clear(buf)
	return append([]byte(nil), buf...), nil
}

// The verified owner belongs to the encrypted vault entry only. Parse must
// never accept it from pasted JSON or a sign-in response.
type savedCredential struct {
	Credential
	OwnerID string `json:"verified_owner,omitempty"`
}

func Save(path string, c Credential) error {
	return SaveWithOwner(path, c, "")
}

func SaveWithOwner(path string, c Credential, ownerID string) error {
	if _, e := Parse(c.Role, c.Token); e != nil {
		return e
	}
	raw, err := json.Marshal(savedCredential{c, ownerID})
	if err != nil {
		return err
	}
	defer clear(raw)
	packed, err := protect(raw, true)
	if err != nil {
		return err
	}
	return localfile.Write(path, packed)
}
func Load(path string) (Credential, error) {
	c, _, err := LoadWithOwner(path)
	return c, err
}

func LoadWithOwner(path string) (Credential, string, error) {
	packed, e := os.ReadFile(path)
	if e != nil {
		return Credential{}, "", e
	}
	raw, e := protect(packed, false)
	if e != nil {
		return Credential{}, "", e
	}
	defer clear(raw)
	var entry savedCredential
	if json.Unmarshal(raw, &entry) != nil || len(entry.Name) > 256 {
		return Credential{}, "", invalid
	}
	if _, e = Parse(entry.Role, entry.Token); e != nil {
		return Credential{}, "", e
	}
	return entry.Credential, entry.OwnerID, nil
}
func Clear(path string) error {
	err := os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
