package dashen_test

import (
	"net/http"
	"path"
	"sync/atomic"
	"testing"

	"ow-cn-stats-tool/internal/dashen"
)

func TestOlderResponseCannotReplaceRefreshedCard(t *testing.T) {
	waiting, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	c := dashen.New(account, wire(func(r *http.Request) (*http.Response, error) {
		switch path.Base(r.URL.Path) {
		case "queryCard":
			if calls.Add(1) == 1 {
				close(waiting)
				<-release
				return response(`{"code":0,"data":{"bnetId":"123","customerToken":"fixture","level":1}}`)
			}
			return response(`{"code":0,"data":{"bnetId":"123","customerToken":"fixture","level":2}}`)
		default:
			return response(`{"code":0,"data":{}}`)
		}
	}), dashen.NewCatalog())
	done := make(chan error, 1)
	go func() { _, err := c.Self(t.Context(), true); done <- err }()
	<-waiting
	fresh, err := c.Self(t.Context(), true)
	close(release)
	firstErr := <-done
	cached, cacheErr := c.Self(t.Context(), false)
	if err != nil || firstErr != nil || cacheErr != nil || fresh.Level != "2" || cached.Level != fresh.Level || calls.Load() != 2 {
		t.Fatalf("fresh=%q cached=%q requests=%d errors=%v/%v/%v", fresh.Level, cached.Level, calls.Load(), err, firstErr, cacheErr)
	}
}
