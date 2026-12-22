// SPDX-License-Identifier: GPL-3.0-only

package dashen

import "testing"

func TestCatalogHeroID(t *testing.T) {
	c := NewCatalog()
	if c.HeroID("温斯顿") != "207165582859042825" || c.HeroID("国王大道") != "" || c.HeroID("温斯") != "" {
		t.Fatal("expected a unique, exact hero name")
	}
	c.merge(map[string]string{
		"207165582859042999": "温斯顿",
		"20716558285904299x": "无效英雄",
		"207165582859043000": "D.Va",
	})
	if c.HeroID("温斯顿") != "" || c.HeroID("无效英雄") != "" || c.HeroID("D.va") != "207165582859043000" {
		t.Fatal("ambiguous, malformed or case-variant ID")
	}
}
