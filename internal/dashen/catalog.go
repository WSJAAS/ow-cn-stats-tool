package dashen

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"ow-cn-stats-tool/internal/localfile"
	"strings"
	"sync"
	"time"
)

type Catalog struct {
	mu    sync.RWMutex
	names map[string]string
}

func NewCatalog() *Catalog {
	return &Catalog{names: map[string]string{
		"207165582859042818": "死神", "207165582859042819": "猎空", "207165582859042820": "天使", "207165582859042821": "半藏", "207165582859042822": "托比昂", "207165582859042823": "莱因哈特", "207165582859042824": "法老之鹰", "207165582859042825": "温斯顿",
		"576460752303423579": "阿努比斯神殿", "576460752303423700": "国王大道", "576460752303423845": "花村", "576460752303423876": "监测站：直布罗陀", "576460752303423956": "努巴尼", "576460752303424175": "好莱坞", "576460752303424195": "多拉多",
	}}
}
func (c *Catalog) Name(guid string) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if v := c.names[guid]; v != "" {
		return v
	}
	if guid == "" {
		return ""
	}
	if len(guid) > 6 {
		return "未知 · " + guid[len(guid)-4:]
	}
	return guid
}

// HeroID is the reverse of the public hero dictionary only. Map names and
// ambiguous labels are never accepted as hero identities.
func (c *Catalog) HeroID(name string) string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	var found string
	for id, n := range c.names {
		if !strings.HasPrefix(id, "2071") || len(id) != 18 || !strings.EqualFold(n, name) {
			continue
		}
		for _, r := range id {
			if r < '0' || r > '9' {
				return ""
			}
		}
		if found != "" {
			return ""
		}
		found = id
	}
	return found
}
func (c *Catalog) merge(data map[string]string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for k, v := range data {
		if len(k) > 0 && len(k) < 40 && len(v) < 150 && v != "" {
			c.names[k] = v
		}
	}
}

// Refresh loads only ID/name pairs, never third-party images or scripts.
func (c *Catalog) Refresh(ctx context.Context, path string, tr http.RoundTripper) error {
	if raw, e := os.ReadFile(path); e == nil && len(raw) < 512000 {
		var prev map[string]string
		if json.Unmarshal(raw, &prev) == nil && len(prev) > 0 {
			c.merge(prev)
			if f, e := os.Stat(path); e == nil && time.Since(f.ModTime()) < 24*time.Hour {
				return nil
			}
		}
	}
	client := newHTTP(tr)
	fresh := map[string]string{}
	for _, part := range []string{"hero", "map"} {
		req, _ := http.NewRequestWithContext(ctx, "GET", "https://s.166.net/config/ds_ow/ow_"+part+"_config.json", nil)
		resp, e := client.Do(req)
		if e != nil {
			return ErrNetwork
		}
		var items []object
		decoder := json.NewDecoder(io.LimitReader(resp.Body, 2<<20))
		decoder.UseNumber()
		e = decoder.Decode(&items)
		resp.Body.Close()
		if resp.StatusCode != 200 || e != nil || len(items) == 0 {
			return errors.New("字典暂时无法更新")
		}
		for _, item := range items {
			if id, n := item.str("heroGuid", "guid"), item.str("name"); id != "" && n != "" {
				fresh[id] = n
			}
		}
		c.merge(fresh)
	}
	raw, _ := json.Marshal(fresh)
	return localfile.Write(path, raw)
}
