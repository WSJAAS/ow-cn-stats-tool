package dashen_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"ow-cn-stats-tool/internal/dashen"
)

func TestOfficialDictionary(t *testing.T) {
	if os.Getenv("OW_TEST_CDN") != "1" {
		t.Skip("需要显式启用网易公开字典实测")
	}
	path := filepath.Join(t.TempDir(), "names.json")
	c := dashen.NewCatalog()
	if e := c.Refresh(context.Background(), path, nil); e != nil {
		t.Fatal(e)
	}
	again := dashen.NewCatalog()
	if err := again.Refresh(context.Background(), path, wire(func(r *http.Request) (*http.Response, error) { t.Fatal("已缓存仍联网"); return nil, nil })); err != nil {
		t.Fatal(err)
	}
	for id, want := range map[string]string{"576460752303423963": "沃斯卡娅工业区", "207165582859042820": "天使"} {
		if got := again.Name(id); got != want {
			t.Errorf("%s 得到 %q", id, got)
		}
	}
}
func TestCheckBoundAccount(t *testing.T) {
	api := dashen.New(account, wire(func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/v1/a19ld5tool/share/getReport" || r.URL.Query().Get("roleId") != account.Role || r.URL.Query().Get("token") != account.Token {
			t.Error("账号测活参数错误")
		}
		return response(`{"code":0,"data":{"user":{"name":"战网名称#2222"}}}`)
	}), dashen.NewCatalog())
	name, e := api.Validate(context.Background())
	if e != nil || name != "战网名称#2222" {
		t.Error(name, e)
	}
}
