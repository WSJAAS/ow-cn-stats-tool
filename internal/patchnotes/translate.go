// SPDX-License-Identifier: GPL-3.0-only

package patchnotes

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

func containsHan(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0
}

// Inspect the actual prose. A localized date or an English hero name is not
// enough to determine the language of a release.
func IsChinese(n Note) bool {
	han, latin := 0, 0
	for _, s := range n.Sections {
		for _, l := range s.Lines {
			if l.Kind == "hero" || l.Kind == "ability" {
				continue
			}
			for _, r := range l.Text {
				if unicode.Is(unicode.Han, r) {
					han++
				} else if unicode.Is(unicode.Latin, r) {
					latin++
				}
			}
		}
	}
	if han == 0 && latin == 0 {
		if containsHan(n.Title) {
			return true
		}
		for _, s := range n.Sections {
			if containsHan(s.Title) {
				return true
			}
		}
	}
	return han > 0 && han*4 >= latin
}

var (
	errTranslation = errors.New("翻译服务暂不可用，未翻译的内容保留原文")
	errLimit       = errors.New("翻译服务已达限额，未翻译的内容保留原文")
	numbers        = regexp.MustCompile(`[+−-]?[0-9]+(?:\.[0-9]+)?%?`)
)

// Only send public, English patch text. No account, game data, search or
// selected player is part of this request. MyMemory limits q to 500 bytes.
func translateBatch(ctx context.Context, client *http.Client, lines []string) ([]string, error) {
	text := strings.Join(lines, "\n")
	if len(text) > 500 || containsHan(text) {
		return nil, errTranslation
	}
	q := url.Values{"langpair": {"en|zh-CN"}, "q": {text}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.mymemory.translated.net/get?"+q.Encode(), nil)
	if err != nil {
		return nil, errTranslation
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, errTranslation
	}
	defer resp.Body.Close()
	if resp.StatusCode == 429 {
		return nil, errLimit
	}
	if resp.StatusCode != 200 {
		return nil, errTranslation
	}
	var v struct {
		ResponseData   struct{ TranslatedText string }
		ResponseStatus json.Number
		QuotaFinished  bool
	}
	if json.NewDecoder(io.LimitReader(resp.Body, 128<<10)).Decode(&v) != nil {
		return nil, errTranslation
	}
	if v.QuotaFinished || v.ResponseStatus.String() == "429" {
		return nil, errLimit
	}
	if v.ResponseStatus.String() != "200" {
		return nil, errTranslation
	}
	tr := strings.TrimSpace(html.UnescapeString(v.ResponseData.TranslatedText))
	if tr == "" || strings.ContainsRune(tr, '\x00') || len(tr) > 8*len(text)+256 {
		return nil, errTranslation
	}
	out := strings.Split(tr, "\n")
	if len(out) != len(lines) {
		return nil, errTranslation
	}
	for i := range out {
		out[i] = strings.TrimSpace(out[i])
		// Never put a changed value on an ability or shift changes between heroes.
		if out[i] == "" || !slices.Equal(numbers.FindAllString(lines[i], -1), numbers.FindAllString(out[i], -1)) {
			return nil, errTranslation
		}
	}
	return out, nil
}

func fragments(s string) []string {
	var result []string
	for len(s) > 500 {
		k := strings.LastIndexAny(s[:500], " \t\n")
		if k < 1 {
			k = 500
			for !utf8.RuneStart(s[k]) {
				k--
			}
		} else {
			k++
		}
		result = append(result, strings.TrimSpace(s[:k]))
		s = strings.TrimSpace(s[k:])
	}
	if s != "" {
		result = append(result, s)
	}
	return result
}

// Translate builds an independent copy. Failed batches stay in English;
// local translations and completed batches remain readable if offline.
func Translate(ctx context.Context, n Note, tr http.RoundTripper) (Note, error) {
	if IsChinese(n) {
		return n, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	client := &http.Client{Transport: tr, Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	result := n
	result.Sections = slices.Clone(n.Sections)
	type field struct {
		dst   *string
		parts []string
	}
	var pending []field
	var queue []string
	lookup := map[string]string{}
	prepare := func(dst *string) {
		s := *dst
		if containsHan(s) || strings.IndexFunc(s, func(r rune) bool { return unicode.Is(unicode.Latin, r) }) < 0 {
			return
		}
		if cn, ok := LocalChinese(s); ok {
			*dst = cn
			return
		}
		parts := fragments(s)
		for _, part := range parts {
			if _, ok := lookup[part]; !ok {
				queue = append(queue, part)
				lookup[part] = part
			}
		}
		pending = append(pending, field{dst, parts})
	}
	if strings.HasPrefix(n.Title, "Overwatch Retail Patch Notes") {
		result.Title = "《守望先锋》正式服补丁说明 · " + n.Date
	} else {
		prepare(&result.Title)
	}
	for i := range result.Sections {
		sec := &result.Sections[i]
		sec.Lines = slices.Clone(sec.Lines)
		prepare(&sec.Title)
		for j := range sec.Lines {
			prepare(&sec.Lines[j].Text)
		}
	}
	var issue error
	for calls := 0; len(queue) > 0; calls++ {
		if ctx.Err() != nil {
			issue = errTranslation
			break
		}
		if calls >= 32 {
			issue = errLimit
			break
		}
		count, size := 1, len(queue[0])
		for count < len(queue) && size+1+len(queue[count]) <= 500 {
			size += 1 + len(queue[count])
			count++
		}
		batch := queue[:count]
		queue = queue[count:]
		translated, err := translateBatch(ctx, client, batch)
		if err != nil {
			issue = err
			break
		}
		for j, line := range batch {
			lookup[line] = translated[j]
		}
	}
	for _, f := range pending {
		// A partially translated sentence must not change a quantity, break a
		// decimal at the byte limit, or insert spaces into the original.
		complete := true
		for i, s := range f.parts {
			if lookup[s] == s {
				complete = false
				break
			}
			f.parts[i] = lookup[s]
		}
		if complete {
			joined := strings.Join(f.parts, " ")
			if slices.Equal(numbers.FindAllString(*f.dst, -1), numbers.FindAllString(joined, -1)) {
				*f.dst = joined
			} else {
				issue = errTranslation
			}
		}
	}
	return result, issue
}
