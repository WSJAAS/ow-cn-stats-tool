// SPDX-License-Identifier: GPL-3.0-only

package patchnotes

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"
)

func translationNote(lines ...string) Note {
	s := Section{Title: "6v6 Hero Updates", Mode: "6v6"}
	for _, text := range lines {
		s.Lines = append(s.Lines, Line{Kind: "text", Text: text})
	}
	return Note{Title: "Overwatch Retail Patch Notes – December 18, 2026", Date: "2026-12-18", Sections: []Section{s}}
}

func translatedReply(text string) *http.Response {
	quoted, _ := json.Marshal(text)
	return patchReply(200, fmt.Sprintf(`{"responseStatus":200,"responseData":{"translatedText":%s}}`, quoted))
}

func translationQuery(t *testing.T, r *http.Request) string {
	t.Helper()
	q := r.URL.Query()
	if r.Method != http.MethodGet || r.URL.Scheme != "https" || r.URL.Host != "api.mymemory.translated.net" ||
		r.URL.Path != "/get" || r.URL.User != nil || r.Body != nil || len(q) != 2 ||
		len(q["q"]) != 1 || len(q["langpair"]) != 1 || q.Get("langpair") != "en|zh-CN" {
		t.Fatal("unexpected translation destination, payload or query parameters")
	}
	for _, header := range []string{"Authorization", "Cookie", "Referer", "GL-Bigdata-Auth-Token", "GL-Bigdata-Role-Id", "X-App-Token"} {
		if r.Header.Get(header) != "" {
			t.Fatal("unexpected private header", header)
		}
	}
	text := q.Get("q")
	if _, ok := r.Context().Deadline(); !ok || len(text) == 0 || len(text) > 500 || !utf8.ValidString(text) || containsHan(text) {
		t.Fatalf("invalid translation batch (%d bytes) or missing deadline", len(text))
	}
	return text
}

func TestTranslateChineseAndLocalTermsStayOffline(t *testing.T) {
	never := patchWire(func(*http.Request) (*http.Response, error) {
		t.Fatal("unexpected request")
		return nil, nil
	})
	cn := Note{Title: "国服补丁说明", Sections: []Section{{Title: "6v6英雄更新", Lines: []Line{
		{Kind: "hero", Text: "D.Va"}, {Kind: "ability", Text: "Defense Matrix"},
		{Kind: "text", Text: "修复了技能效果显示异常的问题。"},
	}}}}
	before, _ := json.Marshal(cn)
	got, err := Translate(t.Context(), cn, never)
	after, _ := json.Marshal(got)
	if err != nil || !IsChinese(cn) || string(before) != string(after) {
		t.Fatalf("Chinese note changed: %+v, %v", got, err)
	}

	en := translationNote("Damage increased from 29.5 to 30.", "Cooldown reduced from 5 to 4 seconds.")
	en.Sections = append(en.Sections, Section{Title: "5v5 Hero Updates", Mode: "5v5", Lines: []Line{
		{Kind: "hero", Text: "D.Va"}, {Kind: "ability", Text: "Fusion Cannons"},
		{Kind: "hero", Text: "Junker Queen"}, {Kind: "ability", Text: "Carnage"},
	}})
	before, _ = json.Marshal(en)
	got, err = Translate(t.Context(), en, never)
	after, _ = json.Marshal(en)
	if err != nil || string(before) != string(after) || !strings.Contains(got.Title, en.Date) || !containsHan(got.Title) ||
		len(got.Sections) != 2 || got.Sections[0].Mode != "6v6" || got.Sections[1].Mode != "5v5" ||
		got.Sections[0].Title != "6v6英雄更新" || got.Sections[1].Title != "5v5英雄更新" {
		t.Fatalf("translation mutated original or lost title/mode: %+v, %v", got, err)
	}
	if lines := got.Sections[0].Lines; lines[0].Text != "伤害从29.5提高至30。" || lines[1].Text != "冷却时间从5秒缩短至4秒。" {
		t.Fatalf("local change: %+v", lines)
	}
	if lines := got.Sections[1].Lines; lines[0].Text != "D.Va" || lines[1].Text != "聚变机炮" || lines[2].Text != "渣客女王" || lines[3].Text != "血斩" {
		t.Fatalf("local names: %+v", lines)
	}
}

func TestTranslateMixedTextDeduplicatesPublicFields(t *testing.T) {
	const prose = "The payload now stops at this doorway."
	const second = "Doors open after 2 seconds."
	const mixed = "修复 D.Va 的 HUD。"
	input := translationNote(prose, mixed, second, prose)
	input.Title = "官方说明"
	input.Sections = append(input.Sections, Section{Title: "地图", Mode: "通用", Lines: []Line{{Kind: "dev", Text: second}}})
	calls := 0
	got, err := Translate(t.Context(), input, patchWire(func(r *http.Request) (*http.Response, error) {
		calls++
		if text := translationQuery(t, r); text != prose+"\n"+second {
			t.Fatalf("batch should contain only two unique public English lines: %q", text)
		}
		return translatedReply("运载目标在门口停下。\n大门会在 2 秒后打开。"), nil
	}))
	if err != nil || calls != 1 || got.Title != input.Title || got.Sections[1].Title != "地图" {
		t.Fatalf("unexpected mixed translation: %+v, %v; calls=%d", got, err, calls)
	}
	lines := got.Sections[0].Lines
	if lines[0].Text != "运载目标在门口停下。" || lines[3] != lines[0] || lines[1].Text != mixed ||
		lines[2].Text != "大门会在 2 秒后打开。" || got.Sections[1].Lines[0] != (Line{Kind: "dev", Text: lines[2].Text}) {
		t.Fatalf("wrong destinations: %+v", got)
	}
}

func TestTranslateRejectsBadResponses(t *testing.T) {
	const original = "Bonus went from +12.5% to -3%."
	for _, tc := range []struct {
		name string
		res  *http.Response
		want error
	}{
		{"offline", nil, errTranslation},
		{"redirect", patchReply(302, ""), errTranslation},
		{"unavailable", patchReply(503, ""), errTranslation},
		{"rate limit", patchReply(429, ""), errLimit},
		{"quota", patchReply(200, `{"quotaFinished":true,"responseStatus":200}`), errLimit},
		{"service limit", patchReply(200, `{"responseStatus":"429"}`), errLimit},
		{"bad JSON", patchReply(200, "{"), errTranslation},
		{"extra line", translatedReply("加成从 +12.5% 到 -3%。\n多余的段落。"), errTranslation},
		{"changed value", translatedReply("加成从 +12.4% 到 -3%。"), errTranslation},
		{"lost percentage", translatedReply("加成从 +12.5 到 -3%。"), errTranslation},
		{"swapped signs", translatedReply("加成从 -12.5% 到 +3%。"), errTranslation},
		{"missing sign", translatedReply("加成从 12.5% 到 -3%。"), errTranslation},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			got, err := Translate(t.Context(), translationNote(original), patchWire(func(r *http.Request) (*http.Response, error) {
				calls++
				if calls != 1 || translationQuery(t, r) != original {
					t.Fatal("unexpected retry or redirect")
				}
				if tc.res == nil {
					return nil, errors.New("simulated network failure")
				}
				if tc.res.StatusCode == 302 {
					tc.res.Header.Set("Location", "https://example.invalid/other")
				}
				return tc.res, nil
			}))
			if !errors.Is(err, tc.want) || calls != 1 || got.Sections[0].Lines[0].Text != original {
				t.Fatalf("invalid response must preserve the original: %+v, %v", got, err)
			}
		})
	}
}

func TestTranslateBatchKeepsNumbersOnTheirLines(t *testing.T) {
	in := translationNote("Door closes after 8 seconds.", "Wall appears for 12 seconds.")
	got, err := Translate(t.Context(), in, patchWire(func(r *http.Request) (*http.Response, error) {
		translationQuery(t, r)
		return translatedReply("大门在 8 秒后关闭，墙壁出现 12 秒。\n墙壁出现。"), nil
	}))
	if !errors.Is(err, errTranslation) || !reflect.DeepEqual(got.Sections[0].Lines, in.Sections[0].Lines) {
		t.Fatalf("numeric changes moved between source lines: %+v, %v", got, err)
	}
}

func TestTranslateLongTextPreservesDecimal(t *testing.T) {
	const value = "+12.75%"
	text := strings.Repeat("x", 494) + " " + value + " bonus " + strings.Repeat("é", 270)
	calls := 0
	got, err := Translate(t.Context(), translationNote(text), patchWire(func(r *http.Request) (*http.Response, error) {
		calls++
		q := translationQuery(t, r)
		if strings.ContainsAny(q, "0123456789.%+") && !strings.Contains(q, value) {
			t.Errorf("fragment split a signed decimal at %d bytes", len(q))
		}
		return translatedReply("译" + q), nil
	}))
	if err != nil || calls < 3 || strings.Count(got.Sections[0].Lines[0].Text, value) != 1 {
		t.Fatalf("long paragraph lost its decimal, calls=%d error=%v", calls, err)
	}
}

func TestTranslatePartialFailureRestoresWholeField(t *testing.T) {
	paragraph := strings.Repeat("This paragraph has multiple parts. ", 20) + "End."
	calls := 0
	got, err := Translate(t.Context(), translationNote(paragraph), patchWire(func(r *http.Request) (*http.Response, error) {
		calls++
		translationQuery(t, r)
		if calls == 1 {
			return translatedReply("已翻译前半部分。"), nil
		}
		return patchReply(503, ""), nil
	}))
	if calls != 2 || !errors.Is(err, errTranslation) || got.Sections[0].Lines[0].Text != paragraph {
		t.Fatalf("fragment failure left a partially translated field, calls=%d error=%v", calls, err)
	}
}

func TestTranslateRequestBudget(t *testing.T) {
	lines := make([]string, 34)
	for i := range lines {
		lines[i] = fmt.Sprintf("Message %d %s", i, strings.Repeat("x", 300))
	}
	calls := 0
	got, err := Translate(t.Context(), translationNote(lines...), patchWire(func(r *http.Request) (*http.Response, error) {
		calls++
		q := translationQuery(t, r)
		return translatedReply(strings.Replace(q, "Message", "说明", 1)), nil
	}))
	out := got.Sections[0].Lines
	if !errors.Is(err, errLimit) || calls != 32 || !strings.HasPrefix(out[0].Text, "说明") || out[32].Text != lines[32] || out[33].Text != lines[33] {
		t.Fatalf("budget exceeded or untouched fields lost: calls=%d err=%v", calls, err)
	}
}
