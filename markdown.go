package main

import (
	"bytes"
	"html"
	"net/url"
	"path"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

var kindWikiLink = ast.NewNodeKind("WikiLink")

type wikiLink struct {
	ast.BaseInline
	label, href  string
	image, embed bool
}

func (n *wikiLink) Kind() ast.NodeKind { return kindWikiLink }
func (n *wikiLink) Dump(source []byte, level int) {
	ast.DumpHelper(n, source, level, map[string]string{"Label": n.label}, nil)
}

type wikiLinks struct{ document, vault string }

func (s *server) renderMarkdown(data []byte, document string) ([]byte, error) {
	document, err := cleanRelative(document)
	if err != nil {
		return nil, err
	}
	links := &wikiLinks{document: document}
	for dir := path.Dir(document); ; dir = path.Dir(dir) {
		if info, err := s.rootFS.Stat(path.Join(dir, ".obsidian")); err == nil && info.IsDir() {
			links.vault = dir
			break
		}
		if dir == "." {
			break
		}
	}
	md := goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.TaskList, links))
	var rendered bytes.Buffer
	if err := md.Convert(data, &rendered); err != nil {
		return nil, err
	}
	return rendered.Bytes(), nil
}

func (p *wikiLinks) Extend(md goldmark.Markdown) {
	md.Parser().AddOptions(parser.WithInlineParsers(util.Prioritized(p, 150)))
	md.Renderer().AddOptions(renderer.WithNodeRenderers(util.Prioritized(p, 150)))
}

func (p *wikiLinks) Trigger() []byte { return []byte{'[', '!'} }

func (p *wikiLinks) Parse(parent ast.Node, block text.Reader, pc parser.Context) ast.Node {
	line, _ := block.PeekLine()
	embed := bytes.HasPrefix(line, []byte("![["))
	offset := 0
	if embed {
		offset = 1
		line = line[1:]
	}
	if !bytes.HasPrefix(line, []byte("[[")) || block.PrecendingCharacter() == '!' || pc.IsInLinkLabel() {
		return nil
	}
	end := bytes.Index(line[2:], []byte("]]"))
	if end < 0 {
		return nil
	}
	// A bracketed CommonMark link label can also start with "[[". Leave
	// explicit destinations and reference suffixes to the standard parser.
	if tail := line[end+4:]; len(tail) > 0 && (tail[0] == '(' || tail[0] == '[') {
		return nil
	}
	inner := string(line[2 : end+2])
	if strings.ContainsAny(inner, "[]\n\r") {
		return nil
	}
	target, label, hasLabel := strings.Cut(inner, "|")
	target = strings.TrimSpace(target)
	// Block references and non-image embeds remain ordinary source text.
	if target == "" || strings.Contains(target, "#^") {
		return nil
	}
	if !hasLabel {
		label = target
	}
	image := mediaPreviewKind(strings.SplitN(target, "#", 2)[0]) == "image"
	if embed && !image {
		return nil
	}
	block.Advance(end + 4 + offset)
	return &wikiLink{label: label, href: p.destination(target), image: image, embed: embed}
}

func (p *wikiLinks) destination(target string) string {
	file, heading, hasHeading := strings.Cut(target, "#")
	if strings.ContainsAny(file, "\\\x00") || strings.ContainsFunc(target, unicode.IsControl) || strings.HasPrefix(file, "//") {
		return ""
	}
	// Wiki paths are literal filenames, not URI references or encoded URLs.
	// Reject URI schemes while retaining full-width punctuation in note titles.
	if colon := strings.IndexByte(file, ':'); colon >= 0 && !strings.Contains(file[:colon], "/") {
		return ""
	}
	resolved := p.document
	if file != "" {
		base := path.Dir(p.document)
		if p.vault != "" && strings.Contains(file, "/") && !strings.HasPrefix(file, "./") && !strings.HasPrefix(file, "../") {
			base = p.vault
		}
		if strings.HasPrefix(file, "/") {
			base = p.vault
			if base == "" {
				base = "."
			}
			file = strings.TrimPrefix(file, "/")
		}
		var err error
		// Do not path.Join before validation: it could erase a leading traversal.
		resolved, err = cleanRelative(base + "/" + file)
		if err != nil {
			return ""
		}
		if mediaPreviewKind(resolved) != "image" && !strings.EqualFold(path.Ext(resolved), ".md") {
			resolved += ".md"
		}
	}
	page := "/markdown.html"
	if mediaPreviewKind(resolved) == "image" {
		page = "/api/media"
	}
	u := url.URL{Path: page, RawQuery: url.Values{"path": {resolved}}.Encode()}
	if hasHeading {
		u.Fragment = markdownHeadingID(heading)
	}
	return u.String()
}

// Keep this normalization aligned with headingID in web/markdown.js.
func markdownHeadingID(value string) string {
	var result strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(value)) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) || unicode.IsMark(r) || r == '_' || r == '-' {
			result.WriteRune(r)
		} else if unicode.IsSpace(r) || r == '\ufeff' {
			result.WriteByte('-')
		}
	}
	if result.Len() == 0 {
		return "section"
	}
	return result.String()
}

func (p *wikiLinks) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(kindWikiLink, func(w util.BufWriter, source []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		n := node.(*wikiLink)
		var output string
		if n.href == "" {
			output = `<span aria-disabled="true" title="无法访问此链接">` + html.EscapeString(n.label) + `</span>`
		} else if n.embed {
			output = `<img data-wikiimage="true" src="` + html.EscapeString(n.href) + `" alt="` + html.EscapeString(n.label) + `">`
		} else if n.image {
			output = `<a data-wikiimage="true" href="` + html.EscapeString(n.href) + `">` + html.EscapeString(n.label) + `</a>`
		} else {
			output = `<a data-wikilink="true" href="` + html.EscapeString(n.href) + `">` + html.EscapeString(n.label) + `</a>`
		}
		_, err := w.WriteString(output)
		return ast.WalkContinue, err
	})
}
