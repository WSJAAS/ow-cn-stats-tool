package desktop

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const official = "https://ds.163.com"

// Enabled only for a user-initiated local check. This file never receives URLs,
// identities, API responses or error texts. A normal launch creates no record.
func verificationLog(dir string) func(string) {
	path := filepath.Join(dir, "check-progress.txt")
	_ = os.WriteFile(path, nil, 0600)
	var mu sync.Mutex
	return func(event string) {
		switch event {
		case "window", "ready", "login-window", "waiting", "sign-in", "choose", "authorizing", "approved", "unbound", "retry", "unavailable", "signed-in", "profile", "matches", "detail", "login-timeout", "validation-offline", "validation-expired", "validation-empty", "validation-failed", "profile-failed", "matches-failed", "detail-failed", "matches-empty", "login-cancelled":
		case "starting", "index-ready", "index-open", "path-unavailable", "access-denied", "login-panel":
		case "qr-ready", "qr-expired", "qr-missing", "qr-blocked", "qr-rejected", "qr-scanned", "qr-stalled", "qr-refresh", "check-roles":
		default:
			if !strings.HasPrefix(event, "sqlite-") {
				return
			}
			if _, e := strconv.Atoi(strings.TrimPrefix(event, "sqlite-")); e != nil {
				return
			}
		}
		mu.Lock()
		defer mu.Unlock()
		f, e := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0600)
		if e != nil {
			return
		}
		defer f.Close()
		_, _ = f.WriteString(time.Now().Format("15:04:05") + " " + event + "\n")
	}
}
