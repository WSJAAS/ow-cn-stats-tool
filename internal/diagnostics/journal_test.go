package diagnostics_test

import (
	"os"
	"ow-cn-stats-tool/internal/diagnostics"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestJournalLimitsAndRedaction(t *testing.T) {
	dir := t.TempDir()
	log := diagnostics.Open(dir)
	log.Record("qr-ready", "waiting", 0, 0, time.Second)
	log.Record("https://example.invalid/?token=private", "ok", 0, 0, 0)
	log.Record("roles", "private", 0, 0, 0)
	log.Record("roles", "denied", 403, 402, 135*time.Millisecond)
	entries := log.Recent()
	if len(entries) != 2 || entries[0].Step != "roles" || entries[0].HTTP != 403 || entries[0].Milliseconds != 135 {
		t.Fatal(entries)
	}
	for i := 0; i < 3500; i++ {
		log.Record("search", "ok", 200, 0, time.Millisecond)
	}
	if len(log.Recent()) != 200 {
		t.Fatal("列表上限错误")
	}
	reopened := diagnostics.Open(dir)
	if len(reopened.Recent()) != 200 {
		t.Fatal("重启后日志缺失")
	}
	path, err := log.Export()
	if err != nil {
		t.Fatal(err)
	}
	b, e := os.ReadFile(path)
	if e != nil || strings.Contains(string(b), "private") || strings.Contains(string(b), "token=") || !strings.Contains(string(b), "search") {
		t.Fatal("导出含敏感字段或为空", e)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "logs", "*.jsonl"))
	if len(files) != 2 {
		t.Fatal("未轮换", len(files))
	}
	for _, f := range files {
		if info, err := os.Stat(f); err != nil || info.Size() > 257*1024 {
			t.Fatal("文件过大")
		}
	}
	if err = log.Clear(); err != nil || len(log.Recent()) != 0 || len(diagnostics.Open(dir).Recent()) != 0 {
		t.Fatal("清理失败", err)
	}
	if _, err = os.Stat(path); err != nil {
		t.Fatal("用户导出的文件不应被清理")
	}
}
