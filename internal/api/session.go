package api

import (
	"context"
	"errors"
	"net/http"
	"os"
	"ow-cn-stats-tool/internal/auth"
	"ow-cn-stats-tool/internal/config"
	"ow-cn-stats-tool/internal/dashen"
	"ow-cn-stats-tool/internal/diagnostics"
	"ow-cn-stats-tool/internal/store"
	"path/filepath"
	"strings"
	"sync"
)

type Command func(ctx context.Context, action string, p config.Settings) error

type Server struct {
	dir             string
	db              *store.DB
	catalog         *dashen.Catalog
	tr              http.RoundTripper
	command         Command
	mu              sync.Mutex
	settingsMu      sync.Mutex
	prefs           config.Settings
	client          *dashen.Client
	name            string
	owner           string
	previewOwner    string // Last verified ID from DPAPI. Never grants online access.
	notice          string
	attempt         uint64
	revision        uint64
	indexGeneration uint64
	archives        archiveState
	// Observe is optional and only receives fixed event names, never upstream data.
	Observe    func(event string)
	IndexIssue string
	Log        *diagnostics.Journal
}

func (s *Server) Event(name string) {
	switch name {
	case "window", "ready", "login-panel", "signed-in", "profile", "logout", "shutdown", "mini", "main", "settings", "qr-refresh", "check-roles":
		s.Log.Record(name, "ok", 0, 0, 0)
	case "login-timeout":
		s.Log.Record(name, "timeout", 0, 0, 0)
	case "login-cancelled":
		s.Log.Record(name, "cancelled", 0, 0, 0)
	}
	if s.Observe != nil {
		s.Observe(name)
	}
}

func New(dir string, db *store.DB, catalog *dashen.Catalog, tr http.RoundTripper, command Command) *Server {
	s := &Server{dir: dir, db: db, catalog: catalog, tr: tr, command: command, prefs: config.Load(filepath.Join(dir, "settings.json")), Log: diagnostics.Open(dir)}
	s.Log.Record("startup", "ok", 0, 0, 0)
	if cred, owner, err := auth.LoadWithOwner(s.path()); err == nil {
		s.client = dashen.New(cred, tr, catalog)
		s.client.Journal = s.Log
		s.name = cred.Name
		s.previewOwner = owner
	} else if !os.IsNotExist(err) {
		s.Log.Record("session-lost", "failed", 0, 0, 0)
		s.notice = "无法读取本机保存的凭据，请重新登录"
	}
	return s
}
func (s *Server) path() string { return filepath.Join(s.dir, "credential.dat") }

// Persist only a verified self card that was successfully archived. Use the
// login/logout lock so a delayed save cannot replace a new account's vault.
func (s *Server) rememberPreviewOwner(ctx context.Context, stamp uint64, id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "0" || id == s.previewOwner || id != s.owner || s.client == nil ||
		ctx.Err() != nil || stamp != s.archives.generation.Load() {
		return
	}
	cred, err := auth.Load(s.path())
	if err == nil && s.client.MatchesCredential(cred) && auth.SaveWithOwner(s.path(), cred, id) == nil {
		s.previewOwner = id
	}
}

func (s *Server) Settings() config.Settings { s.mu.Lock(); defer s.mu.Unlock(); return s.prefs }
func (s *Server) Session() map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return map[string]any{"signedIn": s.client != nil, "name": s.name, "notice": s.notice, "revision": s.revision, "settings": s.prefs, "indexIssue": s.IndexIssue, "archiveIssue": s.ArchiveIssue()}
}
func (s *Server) BeginLogin() uint64 { s.mu.Lock(); defer s.mu.Unlock(); s.attempt++; return s.attempt }
func (s *Server) CancelLogin(n uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if n == s.attempt {
		s.attempt++
	}
}

var errChanged = errors.New("登录状态已变化，请重试")
var errLocal = errors.New("本地数据无法读写，请检查存储空间和目录权限")
var errInput = errors.New("请检查输入内容")

func (s *Server) Login(ctx context.Context, n uint64, c auth.Credential) error {
	candidate := dashen.New(c, s.tr, s.catalog)
	candidate.Journal = s.Log
	name, e := candidate.Validate(ctx)
	if e != nil {
		return e
	}
	if strings.Contains(name, "#") || c.Name == "" {
		c.Name = name
	}
	s.mu.Lock()
	if n != s.attempt || ctx.Err() != nil {
		s.mu.Unlock()
		return errChanged
	}
	if e = auth.Save(s.path(), c); e != nil {
		s.mu.Unlock()
		s.Log.Record("signed-in", "failed", 0, 0, 0)
		return errLocal
	}
	s.attempt++
	s.revision++
	s.archives.invalidate()
	s.client = candidate
	s.owner, s.previewOwner = "", ""
	s.notice = ""
	s.name = c.Name
	s.mu.Unlock()
	s.Event("signed-in")
	return nil
}
func (s *Server) logout() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attempt++
	s.revision++
	s.archives.invalidate()
	s.client = nil
	s.owner, s.previewOwner = "", ""
	s.name = ""
	s.notice = ""
	if auth.Clear(s.path()) != nil {
		s.notice = "凭据文件删除失败，请检查目录权限"
		return errLocal
	}
	return nil
}

func (s *Server) setPrefs(ctx context.Context, p config.Settings) error {
	if p.Scale == "" {
		p.Scale = "auto"
	}
	if e := p.Check(); e != nil {
		return e
	}
	s.settingsMu.Lock()
	defer s.settingsMu.Unlock()
	before := s.Settings()
	if e := s.command(ctx, "settings", p); e != nil {
		return e
	}
	if e := config.Save(filepath.Join(s.dir, "settings.json"), p); e != nil {
		_ = s.command(ctx, "settings", before)
		return errLocal
	}
	s.mu.Lock()
	if s.prefs.DisableArchive != p.DisableArchive {
		s.archives.invalidate()
	}
	s.prefs = p
	s.mu.Unlock()
	return nil
}

func (s *Server) library() (store.Library, error) {
	l, e := s.db.Library()
	if e != nil {
		return l, errLocal
	}
	return l, nil
}
