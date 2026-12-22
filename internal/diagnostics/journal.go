// Package diagnostics accepts only enumerated event names and bounded numbers.
// It cannot record URLs, headers, identity fields, clipboard text or error strings.
package diagnostics

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

const sizeLimit = 256 << 10
const keep = 200

var knownSteps = strings.Fields(`startup index window ready dictionary login-panel login-cancelled login-timeout waiting sign-in qr-ready qr-expired qr-refresh qr-missing qr-blocked qr-scanned qr-rejected qr-stalled website web-account web-passport web-qr web-poll web-permission page-loaded page-failed website-confirmed check-roles roles choose unbound authorize authorizing approved retry unavailable validate signed-in manual check logout search card summary matches detail profile hotkey settings mini main clear-history diagnostics shutdown session-lost app-hidden`)
var knownResults = strings.Fields(`ok waiting warning failed denied activity expired offline timeout busy invalid empty cancelled cached blocked partial stale retry format unavailable`)

type Entry struct {
	At           time.Time `json:"at"`
	Session      string    `json:"session"`
	Step         string    `json:"step"`
	Result       string    `json:"result"`
	HTTP         int       `json:"http,omitempty"`
	Code         int       `json:"code,omitempty"`
	Milliseconds int64     `json:"ms,omitempty"`
}

func (e Entry) valid() bool {
	_, err := hex.DecodeString(e.Session)
	return err == nil && len(e.Session) == 8 && slices.Contains(knownSteps, e.Step) && slices.Contains(knownResults, e.Result) && e.HTTP >= 0 && e.HTTP <= 599 && e.Code >= -999999 && e.Code <= 999999 && e.Milliseconds >= 0 && e.Milliseconds < 86400000
}

type Journal struct {
	mu           sync.Mutex
	dir, session string
	entries      []Entry
	unavailable  bool
}

func Open(dataDir string) *Journal {
	var b [4]byte
	rand.Read(b[:])
	j := &Journal{dir: filepath.Join(dataDir, "logs"), session: hex.EncodeToString(b[:]), entries: []Entry{}}
	if err := os.MkdirAll(j.dir, 0700); err != nil {
		j.unavailable = true
		return j
	}
	for _, path := range []string{j.previous(), j.current()} {
		f, e := os.Open(path)
		if e != nil {
			continue
		}
		if info, e := f.Stat(); e == nil && info.Size() <= sizeLimit+4096 {
			in := bufio.NewScanner(f)
			for in.Scan() {
				var record Entry
				if json.Unmarshal(in.Bytes(), &record) == nil && record.valid() {
					j.add(record)
				}
			}
		}
		f.Close()
	}
	return j
}
func (j *Journal) current() string  { return filepath.Join(j.dir, "latest.jsonl") }
func (j *Journal) previous() string { return filepath.Join(j.dir, "previous.jsonl") }
func (j *Journal) add(e Entry) {
	if len(j.entries) >= keep {
		copy(j.entries, j.entries[1:])
		j.entries = j.entries[:keep-1]
	}
	j.entries = append(j.entries, e)
}
func (j *Journal) Record(step, result string, status, code int, elapsed time.Duration) {
	if j == nil {
		return
	}
	if code < -999999 || code > 999999 {
		code = 0
	}
	entry := Entry{time.Now().Round(0), j.session, step, result, status, code, elapsed.Milliseconds()}
	if !entry.valid() {
		return
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	j.add(entry)
	line, _ := json.Marshal(entry)
	path := j.current()
	if fi, e := os.Stat(path); e == nil && fi.Size()+int64(len(line))+1 > sizeLimit {
		if e = os.Rename(path, j.previous()); e != nil {
			j.unavailable = true
			return
		}
	}
	f, e := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0600)
	if e != nil {
		j.unavailable = true
		return
	}
	_, e = f.Write(append(line, '\n'))
	closeErr := f.Close()
	j.unavailable = e != nil || closeErr != nil
}
func (j *Journal) Recent() []Entry {
	j.mu.Lock()
	defer j.mu.Unlock()
	entries := slices.Clone(j.entries)
	slices.Reverse(entries)
	return entries
}
func (j *Journal) Status() map[string]any {
	entries := j.Recent()
	j.mu.Lock()
	defer j.mu.Unlock()
	return map[string]any{"session": j.session, "entries": entries, "volatile": j.unavailable}
}
func (j *Journal) Clear() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, name := range []string{j.current(), j.previous()} {
		if err := os.Remove(name); err != nil && !os.IsNotExist(err) {
			return errors.New("无法清除本地日志")
		}
	}
	j.entries = []Entry{}
	return nil
}
func (j *Journal) Export() (string, error) {
	data, e := json.MarshalIndent(j.Status(), "", "  ")
	if e != nil {
		return "", e
	}
	name := "report-" + time.Now().Format("20060102-150405.000") + ".json"
	path := filepath.Join(j.dir, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return "", errors.New("无法创建导出文件")
	}
	_, err = f.Write(data)
	end := f.Close()
	if err != nil || end != nil {
		return "", errors.New("无法写入诊断报告")
	}
	return path, nil
}
