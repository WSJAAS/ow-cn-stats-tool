// SPDX-License-Identifier: GPL-3.0-only

package patchnotes

import (
	"errors"
	"io"
	"regexp"
	"strings"
	"time"

	"golang.org/x/net/html"
)

var ErrNoNotes = errors.New("页面中未找到可识别的补丁说明")

var cnDate = regexp.MustCompile(`([0-9]{4})\s*年\s*([0-9]{1,2})\s*月\s*([0-9]{1,2})\s*日`)

// Parse preserves publication order, including separate announcements with
// the same date. Some monthly pages contain a patch inside another patch.
func Parse(r io.Reader) ([]Note, error) {
	doc, err := html.Parse(r)
	if err != nil {
		return nil, err
	}
	var notes []Note
	for root := range doc.Descendants() {
		if root.Type != html.ElementNode {
			continue
		}
		var b noteBuilder
		switch {
		case hasClass(root, "PatchNotes-patch"):
			// July 2025 CN has a detached title just before the patch.
			if prev := sibling(root, false); prev != nil && field(prev) == "title" {
				b.Title = nodeText(prev)
			}
			b.legacy = hasClass(root, "PatchNotes-patch--legacy")
			b.anchor(root)
			for child := range root.ChildNodes() {
				b.walk(child, "text")
			}
		case field(root) == "title" && hasClass(root.Parent, "PatchNotes-body"):
			// February 2026 CN also contains a whole release as flat CMS
			// fields. Only collect that release's consecutive section fields.
			b.Title = nodeText(root)
			for n := sibling(root, true); n != nil && strings.HasPrefix(field(n), "sections["); n = sibling(n, true) {
				b.walk(n, "text")
			}
		default:
			continue
		}
		b.flush("text")
		if b.Date == "" {
			if m := cnDate.FindStringSubmatch(b.Title); m != nil {
				if d, err := time.Parse("2006-1-2", strings.Join(m[1:], "-")); err == nil {
					b.Date = d.Format(time.DateOnly)
				}
			}
		}
		if b.Date != "" && len(b.Sections) != 0 && !hiddenAncestor(root) {
			notes = append(notes, b.Note)
		}
	}
	if len(notes) == 0 {
		return nil, ErrNoNotes
	}
	return notes, nil
}

func attr(n *html.Node, key string) string {
	for _, a := range n.Attr {
		if a.Key == key {
			return a.Val
		}
	}
	return ""
}

func hasClass(n *html.Node, name string) bool {
	for class := range strings.FieldsSeq(attr(n, "class")) {
		if class == name {
			return true
		}
	}
	return false
}

func field(n *html.Node) string { return attr(n, "contentstack-unique-entry-key") }

func sibling(n *html.Node, next bool) *html.Node {
	for n != nil {
		if next {
			n = n.NextSibling
		} else {
			n = n.PrevSibling
		}
		if n != nil && n.Type == html.ElementNode {
			return n
		}
	}
	return nil
}

func hiddenAncestor(n *html.Node) bool {
	for a := n.Parent; a != nil; a = a.Parent {
		// Nested patch roots are separate releases on older CN pages.
		if !hasClass(a, "PatchNotes-patch") && skipNode(a) {
			return true
		}
	}
	return false
}

func skipNode(n *html.Node) bool {
	switch n.Data {
	case "script", "style", "noscript", "template", "nav", "footer", "button", "img", "picture", "svg", "video", "iframe", "blz-button":
		return true
	}
	for class := range strings.FieldsSeq(attr(n, "class")) {
		switch class {
		case "PatchNotes-patch", "PatchNotesTop", "PatchNotesPagination", "PatchNotes-labels", "PatchNotes-date",
			"PatchNotesMapUpdate-beforeAfterText", "PatchNotesMapUpdate-comparisonSlider":
			return true
		}
	}
	return attr(n, "aria-hidden") == "true" || attr(n, "role") == "navigation"
}

func nodeText(n *html.Node) string {
	var text strings.Builder
	var visit func(*html.Node)
	visit = func(n *html.Node) {
		if n.Type == html.TextNode {
			text.WriteString(n.Data)
		} else if n.Type == html.ElementNode && !skipNode(n) {
			if n.Data == "br" {
				text.WriteByte(' ')
			}
			for child := range n.ChildNodes() {
				visit(child)
			}
		}
	}
	visit(n)
	return strings.Join(strings.Fields(text.String()), " ")
}

type noteBuilder struct {
	Note
	legacy bool
	text   strings.Builder
}

func (b *noteBuilder) anchor(n *html.Node) {
	if raw, ok := strings.CutPrefix(attr(n, "id"), "patch-"); ok && b.Date == "" {
		if _, err := time.Parse(time.DateOnly, raw); err == nil {
			b.Date = raw
		}
	}
}

func (b *noteBuilder) section(title string) {
	if title == "" || title == "之前与重做后" {
		return
	}
	previous := ""
	if i := len(b.Sections); i > 0 {
		previous = b.Sections[i-1].Mode
	}
	b.Sections = append(b.Sections, Section{Title: title, Mode: sectionMode(title, previous)})
}

func (b *noteBuilder) flush(kind string) {
	text := strings.Join(strings.Fields(b.text.String()), " ")
	b.text.Reset()
	if text == "" {
		return
	}
	if len(b.Sections) == 0 {
		b.section("通用")
	}
	if strings.HasPrefix(text, "设计师观点") || strings.HasPrefix(strings.ToLower(text), "developer comment") {
		kind = "dev"
	}
	section := &b.Sections[len(b.Sections)-1]
	section.Lines = append(section.Lines, Line{Kind: kind, Text: text})
}

// Consume each text node once. Flush on block boundaries so nested lists
// don't repeat their contents in the parent bullet, and inline tags don't
// split a sentence or insert spaces inside a name.
func (b *noteBuilder) walk(n *html.Node, kind string) {
	if n.Type == html.TextNode {
		b.text.WriteString(n.Data)
		return
	}
	if n.Type != html.ElementNode || skipNode(n) {
		return
	}
	b.anchor(n)
	key := field(n)
	if strings.Contains(key, ".metadata.") {
		return
	}
	switch {
	case hasClass(n, "PatchNotes-patchTitle") || (n.Data == "h3" || n.Data == "h1") && b.Title == "":
		b.Title = nodeText(n)
		return
	case n.Data == "h4" || hasClass(n, "PatchNotes-sectionTitle") || b.legacy && n.Data == "h2" ||
		strings.HasSuffix(key, ".title") && strings.Count(key, ".") == 2:
		b.flush(kind)
		b.section(nodeText(n))
		return
	}
	next := kind
	switch {
	case hasClass(n, "PatchNotesHeroUpdate-name") || strings.HasSuffix(key, ".hero_name"):
		next = "hero"
	case hasClass(n, "PatchNotes-dev") || hasClass(n, "PatchNotesHeroUpdate-dev") ||
		hasClass(n, "PatchNotesGeneralUpdate-dev") || strings.HasSuffix(key, ".dev_comment"):
		next = "dev"
	case hasClass(n, "PatchNotesAbilityUpdate-name") || hasClass(n, "PatchNotesGeneralUpdate-title") ||
		hasClass(n, "PatchNotesMapUpdate-name") || strings.HasSuffix(key, ".title") || strings.HasSuffix(key, ".ability_name"):
		next = "ability"
	case n.Data == "li" && kind != "dev":
		next = "bullet"
	case n.Data == "h2" || n.Data == "h3" || n.Data == "h5" || n.Data == "h6":
		next = "ability"
	case kind == "text" && n.Data == "p" && subheading(n):
		next = "ability"
	}
	block := next != kind
	switch n.Data {
	case "p", "div", "section", "li", "ul", "ol", "br", "tr", "td", "th", "blockquote":
		block = true
	}
	if block {
		b.flush(kind)
	}
	for child := range n.ChildNodes() {
		b.walk(child, next)
	}
	if block {
		b.flush(next)
	}
}

func subheading(n *html.Node) bool {
	if hasClass(n.Parent, "PatchNotesHeroUpdate-generalUpdates") || strings.HasSuffix(field(n.Parent), ".change_description") {
		if next := sibling(n, true); next != nil && (next.Data == "ul" || next.Data == "ol") {
			return true
		}
	}
	for c := range n.ChildNodes() {
		if c.Type == html.TextNode && strings.TrimSpace(c.Data) != "" ||
			c.Type == html.ElementNode && c.Data != "strong" && c.Data != "b" {
			return false
		}
	}
	return true
}
