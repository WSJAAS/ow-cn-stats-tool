// SPDX-License-Identifier: GPL-3.0-only

package desktop

import (
	"context"
	"strings"
	"testing"
	"time"

	"ow-cn-stats-tool/internal/diagnostics"
)

func TestNativeLogFilters(t *testing.T) {
	entries := []diagnostics.Entry{
		{Session: "s1", Step: "web-qr", Result: "waiting"},
		{Session: "s1", Step: "check", Result: "expired"},
		{Session: "s1", Step: "detail", Result: "cached"},
		{Session: "s2", Step: "login-cancelled", Result: "cancelled"},
		{Session: "s2", Step: "profile", Result: "empty"},
		{Session: "s2", Step: "dictionary", Result: "offline"},
		{Session: "s2", Step: "settings", Result: "ok"},
	}
	for group, want := range map[string]string{
		"current": "web-qr check detail",
		"all":     "web-qr check detail login-cancelled profile dictionary settings",
		"issue":   "check dictionary",
		"login":   "web-qr check login-cancelled",
		"stats":   "detail profile dictionary",
	} {
		var got []string
		for _, e := range entries {
			if includeLog(e, group, "s1") {
				got = append(got, e.Step)
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("%s = %v, want %q", group, got, want)
		}
	}
}

func TestNativeLogSummary(t *testing.T) {
	entries := make([]diagnostics.Entry, 31)
	for i := range entries {
		entries[i] = diagnostics.Entry{At: time.Date(2026, 12, 19, 12, 34, 56, 0, time.Local), Session: "testsession", Step: "qr-ready", Result: "ok"}
	}
	entries[0].HTTP, entries[0].Code, entries[0].Milliseconds = 200, -12, 34
	entries[30].Step = "startup"
	text := logSummary(entries)
	lines := strings.Split(text, "\r\n")
	if len(lines) != 30 || strings.Contains(text, "testsession") || strings.Contains(text, "启动程序") {
		t.Fatalf("unexpected summary: %s", text)
	}
	if lines[0] != "12/19 12:34:56  登录码已加载  成功  HTTP 200 · 业务码 -12  34 ms" || lines[1] != "12/19 12:34:56  登录码已加载  成功" {
		t.Fatalf("summary fields: %q", lines[:2])
	}
	if logSummary(nil) != "暂无诊断记录" {
		t.Fatal("empty journal")
	}
}

func TestNativeCancelPanelInvalidatesSubmission(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	u := &nativeUI{}
	u.panelState = panelState{cancelManual: cancel, panelID: 3, panelBusy: true, panelMessage: "正在验证…", logPath: "sample"}
	u.cancelPanel()
	if ctx.Err() == nil || u.panelID == 3 || u.cancelManual != nil || u.panelBusy || u.panelMessage != "" || u.logPath != "" {
		t.Fatal("closed panel retained an active request or stale UI data")
	}
}
