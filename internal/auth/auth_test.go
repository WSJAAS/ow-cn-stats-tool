package auth_test

import (
	"bytes"
	"os"
	"ow-cn-stats-tool/internal/auth"
	"path/filepath"
	"testing"
)

func TestCurrentUserVault(t *testing.T) {
	p := filepath.Join(t.TempDir(), "credential.dat")
	c, err := auth.Parse("", `{"result":{"roleId":9007199254740993,"token":"dummy-secret-123456","nick":"此处#1234"}}`)
	if err != nil || c.Role != "9007199254740993" || c.Name != "此处#1234" {
		t.Fatal("解析失败", err)
	}
	if err = auth.Save(p, c); err != nil {
		t.Fatal(err)
	}
	b, e := os.ReadFile(p)
	if e != nil || bytes.Contains(b, []byte(c.Token)) || bytes.Contains(b, []byte(c.Role)) {
		t.Fatal("明文凭据", e)
	}
	saved, e := auth.Load(p)
	if e != nil || saved != c {
		t.Fatal("解密失败", e)
	}
	b[len(b)-1] ^= 1
	if err = os.WriteFile(p, b, 0600); err != nil {
		t.Fatal(err)
	}
	if _, e := auth.Load(p); e == nil {
		t.Error("损坏文件被接受")
	}
	if err = auth.Clear(p); err != nil {
		t.Fatal(err)
	}
	if _, e := os.Stat(p); !os.IsNotExist(e) {
		t.Fatal("文件未清除")
	}
	for _, bad := range []string{"", "line\nbreak", "{bad", "{}"} {
		if _, e := auth.Parse("122", bad); e == nil {
			t.Errorf("错误输入 %q", bad)
		}
	}
}
