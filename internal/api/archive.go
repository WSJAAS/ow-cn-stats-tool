// SPDX-License-Identifier: GPL-3.0-only

package api

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"sync/atomic"

	"ow-cn-stats-tool/internal/archive"
	"ow-cn-stats-tool/internal/dashen"
)

var (
	errArchiveUnavailable = errors.New("无法打开本机档案库，请检查数据目录和数据库版本")
	errArchiveWrite       = errors.New("档案写入失败，请检查目录权限和可用空间")
	errArchiveRead        = errors.New("档案读取失败，请检查本机档案库")
	errArchiveChanged     = errors.New("档案或账号状态已变化，请重新操作")
)

// Keep archive I/O out of the session lock. The UI may check the status or
// capture a generation without waiting for SQLite or a network response.
type archiveState struct {
	mu         sync.Mutex
	db         *archive.DB
	generation atomic.Uint64
	issue      atomic.Value // string; never include SQLite details or player data
}

// SetArchive attaches a caller-owned database. A failed open still permits
// online queries, with an explicit warning instead of an empty fake library.
func (s *Server) SetArchive(db *archive.DB) {
	a := &s.archives
	a.mu.Lock()
	defer a.mu.Unlock()
	a.db = db
	a.generation.Add(1)
	message := ""
	if db == nil {
		message = errArchiveUnavailable.Error()
	}
	a.issue.Store(message)
}

func (s *Server) ArchiveIssue() string {
	msg, _ := s.archives.issue.Load().(string)
	return msg
}

type archiveGenerationKey struct{}

// ArchiveContext binds a queued worker to the time of the user's action.
func (s *Server) ArchiveContext(ctx context.Context) context.Context {
	return context.WithValue(ctx, archiveGenerationKey{}, s.archives.generation.Load())
}

// ReportPreviewCurrent also guards an already completed read while it waits
// in the desktop message queue. Capture ArchiveContext before starting work.
func (s *Server) ReportPreviewCurrent(ctx context.Context) bool {
	stamp, ok := ctx.Value(archiveGenerationKey{}).(uint64)
	return ok && ctx.Err() == nil && stamp == s.archives.generation.Load()
}

// ReportPreview returns the owner's most recent saved records, never an
// authoritative online page. Only the initial self request (empty id) may
// use the ID from a previous session with this exact credential.
func (s *Server) ReportPreview(ctx context.Context, id, mode string) (archive.Page, bool) {
	return s.ReportPreviewForSeason(ctx, id, mode, "")
}

// An unnumbered preview uses only games previously returned by the default
// query. The offline archive's "all seasons" view is deliberately broader.
func (s *Server) ReportPreviewForSeason(ctx context.Context, id, mode, season string) (archive.Page, bool) {
	if !dashen.ValidSeason(season) || mode != "sport" && mode != "leisure" || ctx.Err() != nil {
		return archive.Page{}, false
	}
	a := &s.archives
	stamp := a.stamp(ctx)
	s.mu.Lock()
	owner := s.owner
	if owner == "" && id == "" {
		owner = s.previewOwner
	}
	allowed := s.client != nil && !s.prefs.DisableArchive && owner != "" && owner != "0" && (id == "" || owner == id)
	s.mu.Unlock()
	if !allowed || stamp != a.generation.Load() {
		return archive.Page{}, false
	}

	// SQLite may be busy. Do not hold the session lock during the read.
	a.mu.Lock()
	if a.db == nil || ctx.Err() != nil || stamp != a.generation.Load() {
		a.mu.Unlock()
		return archive.Page{}, false
	}
	page, err := a.db.ReadSeason(owner, mode, "", "", 1, season)
	a.mu.Unlock()
	s.mu.Lock()
	valid := err == nil && ctx.Err() == nil && stamp == a.generation.Load() &&
		(s.owner == "" || s.owner == owner)
	s.mu.Unlock()
	if !valid {
		return archive.Page{}, false
	}
	return page, true
}

func (a *archiveState) stamp(ctx context.Context) uint64 {
	if n, ok := ctx.Value(archiveGenerationKey{}).(uint64); ok {
		return n
	}
	return a.generation.Load()
}

// Accepted writes finish before crossing a session or preference boundary.
func (a *archiveState) invalidate() {
	a.mu.Lock()
	a.generation.Add(1)
	a.mu.Unlock()
}

func (a *archiveState) write(ctx context.Context, stamp uint64, save func(*archive.DB) error, fullWrite bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	if stamp != a.generation.Load() {
		return errArchiveChanged
	}
	if a.db == nil {
		return errArchiveUnavailable
	}
	if err := save(a.db); err != nil {
		a.issue.Store(errArchiveWrite.Error())
		return errArchiveWrite
	}
	// A supplemental write may have done nothing if the profile failed to
	// save. Do not allow such a no-op to clear the original failure.
	if fullWrite {
		a.issue.Store("")
	}
	return nil
}

// SaveArchive accepts only a typed snapshot from the desktop, not an HTTP
// request body. Explicit saves also work when automatic recording is off.
func (s *Server) SaveArchive(ctx context.Context, p dashen.Profile, mode string, rows []dashen.Match, extras map[string]dashen.RowStats) error {
	if p.Player.ID == "" || p.Player.Name == "" || len(rows) > 0 && mode != "sport" && mode != "leisure" {
		return errInput
	}
	a := &s.archives
	return a.write(ctx, a.stamp(ctx), func(db *archive.DB) error { return db.SaveSnapshot(p, mode, rows, extras) }, true)
}

func (a *archiveState) local(ctx context.Context, route string, p input) (any, error) {
	switch route {
	case "archive-delete", "archives-clear":
		if !p.Confirm || route == "archive-delete" && p.ID == "" {
			return nil, errInput
		}
		err := a.write(ctx, a.stamp(ctx), func(db *archive.DB) error {
			var e error
			if route == "archive-delete" {
				e = db.Delete(p.ID)
			} else {
				e = db.Clear()
			}
			if e == nil {
				a.generation.Add(1)
			}
			return e
		}, true)
		if err != nil {
			return nil, err
		}
		return true, nil
	case "archive-read":
		validMode := p.Mode == "" || p.Mode == "sport" || p.Mode == "leisure"
		validRole := p.Role == "" || p.Role == "tank" || p.Role == "dps" || p.Role == "healer"
		if p.ID == "" || p.Page < 0 || !validMode || !validRole {
			return nil, errInput
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if a.db == nil {
		return nil, errArchiveUnavailable
	}
	var data any
	var err error
	if route == "archives" {
		data, err = a.db.List(p.Name)
	} else if p.Season != "" {
		data, err = a.db.ReadSeason(p.ID, p.Mode, p.Role, p.Name, max(1, p.Page), p.Season)
	} else {
		data, err = a.db.Read(p.ID, p.Mode, p.Role, p.Name, max(1, p.Page))
	}
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errors.New("该档案已不存在，请刷新列表")
	}
	if err != nil {
		a.issue.Store(errArchiveRead.Error())
		return nil, errArchiveRead
	}
	a.issue.CompareAndSwap(errArchiveRead.Error(), "")
	return data, nil
}

// Only the authenticated player's own profile can create a record. List
// pages and row enrichments update existing records and cannot recreate one.
func (a *archiveState) record(ctx context.Context, stamp uint64, p input, result any) bool {
	// A write error is reported via ArchiveIssue without discarding online data.
	_, fullWrite := result.(*dashen.Profile)
	return a.write(ctx, stamp, func(db *archive.DB) error {
		switch v := result.(type) {
		case *dashen.Profile:
			return db.SaveProfile(*v)
		case []dashen.Match:
			return db.SaveMatches(p.ID, p.Mode, v)
		case dashen.RowStats:
			return db.SaveRow(p.ID, p.Match, v)
		case dashen.Detail:
			for _, team := range [][]dashen.Participant{v.Team, v.Enemy} {
				for _, player := range team {
					if player.ID == p.ID {
						// Only the count is stored. Never pass the roster or other IDs.
						stats := dashen.RowStats{FinalHit: player.FinalHit}
						if player.PartyWith != nil {
							stats.PartyNames = make([]string, len(player.PartyWith))
						}
						return db.SaveRow(p.ID, p.Match, stats)
					}
				}
			}
		}
		return nil
	}, fullWrite) == nil
}
