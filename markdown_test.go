package main

import (
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestOpenMarkdownLink(t *testing.T) {
	s, root := testServer(t)
	if err := os.Mkdir(filepath.Join(root, "资料.html"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"资料.html/笔记 #%.MD", "资料.html/图片 #%.PNG", "资料.html/文档 #%.PDF", "资料.html/page.HTM", "资料.html/README"} {
		if err := os.WriteFile(filepath.Join(root, file), []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	c := clientFor(t, ts)
	unauth := get(t, c, ts.URL+"/open?path=README")
	if unauth.StatusCode != http.StatusSeeOther || unauth.Header.Get("Location") != "/login.html" {
		t.Fatalf("unexpected unauthenticated response: %d %s", unauth.StatusCode, unauth.Header.Get("Location"))
	}
	login(t, c, ts.URL)
	for _, tc := range []struct {
		path, page, target, file string
		status                   int
	}{
		{"", "/", "", "", http.StatusSeeOther},
		{"资料.html", "/", "资料.html", "", http.StatusSeeOther},
		{"资料.html/笔记 #%.MD", "/markdown.html", "资料.html/笔记 #%.MD", "", http.StatusSeeOther},
		{"资料.html/图片 #%.PNG", "/api/media", "资料.html/图片 #%.PNG", "", http.StatusSeeOther},
		{"资料.html/文档 #%.PDF", "/api/media", "资料.html/文档 #%.PDF", "", http.StatusSeeOther},
		{"资料.html/page.HTM", "/html.html", "资料.html/page.HTM", "", http.StatusSeeOther},
		{"资料.html/README", "/", "资料.html", "资料.html/README", http.StatusSeeOther},
		{"missing", "", "", "", http.StatusNotFound},
		{"../outside", "", "", "", http.StatusForbidden},
	} {
		t.Run(tc.path, func(t *testing.T) {
			r := get(t, c, ts.URL+"/open?"+url.Values{"path": {tc.path}}.Encode())
			if r.StatusCode != tc.status {
				t.Fatalf("status = %d, want %d", r.StatusCode, tc.status)
			}
			if tc.status == http.StatusSeeOther {
				loc, err := r.Location()
				if err != nil || loc.Path != tc.page || loc.Query().Get("path") != tc.target || loc.Query().Get("file") != tc.file {
					t.Fatalf("unexpected destination: %v (%v)", loc, err)
				}
			}
		})
	}
}

func wikiDestinations(t *testing.T, rendered string) []*url.URL {
	t.Helper()
	matches := regexp.MustCompile(`<a data-wikilink="true" href="([^"]*)">`).FindAllStringSubmatch(rendered, -1)
	links := make([]*url.URL, 0, len(matches))
	for _, match := range matches {
		u, err := url.Parse(html.UnescapeString(match[1]))
		if err != nil {
			t.Fatal(err)
		}
		links = append(links, u)
	}
	return links
}

func TestWikiLinkPaths(t *testing.T) {
	s, root := testServer(t)
	for _, dir := range []string{"vault/.obsidian", "vault/项目/游戏", "vault/nested/.obsidian", "plain/docs"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct{ name, document, source, want, hash string }{
		{"vault relative", "vault/项目/游戏/索引.md", "[[项目/游戏/机制|机制]]", "vault/项目/游戏/机制.md", ""},
		{"cross directory", "vault/项目/游戏/索引.md", "[[知识/设计]]", "vault/知识/设计.md", ""},
		{"short filename", "vault/项目/游戏/索引.md", "[[机制]]", "vault/项目/游戏/机制.md", ""},
		{"explicit relative", "vault/项目/游戏/索引.md", "[[../设计]]", "vault/项目/设计.md", ""},
		{"explicit current", "vault/项目/游戏/索引.md", "[[./子目录/设计]]", "vault/项目/游戏/子目录/设计.md", ""},
		{"missing marker", "plain/docs/index.md", "[[sub/next]]", "plain/docs/sub/next.md", ""},
		{"missing marker root path", "plain/docs/index.md", "[[/sub/next]]", "sub/next.md", ""},
		{"document at browse root", "index.md", "[[next]]", "next.md", ""},
		{"root marker", "vault/项目/游戏/索引.md", "[[/知识/设计]]", "vault/知识/设计.md", ""},
		{"nearest marker", "vault/nested/index.md", "[[项目/设计]]", "vault/nested/项目/设计.md", ""},
		{"literal characters", "vault/项目/游戏/索引.md", "[[游戏：设计 100% & ? +.md#中文 标题！|名称]]", "vault/项目/游戏/游戏：设计 100% & ? +.md", "中文-标题"},
		{"extension", "vault/项目/游戏/索引.md", "[[机制.MD]]", "vault/项目/游戏/机制.MD", ""},
		{"heading only", "vault/项目/游戏/索引.md", "[[#当前标题|跳转]]", "vault/项目/游戏/索引.md", "当前标题"},
		{"empty heading", "vault/项目/游戏/索引.md", "[[机制#!!!]]", "vault/项目/游戏/机制.md", "section"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rendered, err := s.renderMarkdown([]byte(tc.source), tc.document)
			if err != nil {
				t.Fatal(err)
			}
			links := wikiDestinations(t, string(rendered))
			if len(links) != 1 {
				t.Fatalf("want one wiki link: %s", rendered)
			}
			if u := links[0]; u.Path != "/markdown.html" || u.Query().Get("path") != tc.want || u.Fragment != tc.hash {
				t.Fatalf("unexpected destination: %s, want %s #%s", u, tc.want, tc.hash)
			}
		})
	}
}

func TestWikiLinkMarkdownBoundariesAndEscaping(t *testing.T) {
	s, _ := testServer(t)
	source := "[[note|<img src=x onerror=alert(1)> \" &]]\n\n" +
		"`[[inline]]`\n\n```md\n[[fenced]]\n```\n\n    [[indented]]\n\n" +
		"![[embed]] [[note#^block]] \\[[escaped]]\n\n" +
		"[ordinary](../other.md) [outer [[inner]]](other.md) [[bracketed]](bracketed.md) [[reference]][ref]\n\n[ref]: reference.md\n\n<script>alert(1)</script>"
	rendered, err := s.renderMarkdown([]byte(source), "docs/index.md")
	if err != nil {
		t.Fatal(err)
	}
	output := string(rendered)
	if got := len(wikiDestinations(t, output)); got != 1 {
		t.Fatalf("got %d wiki links, want 1: %s", got, output)
	}
	for _, literal := range []string{"[[inline]]", "[[fenced]]", "[[indented]]", "![[embed]]", "[[note#^block]]", "[[escaped]]", `href="../other.md"`, `href="other.md"`, `href="bracketed.md"`, `href="reference.md"`, "&lt;img src=x onerror=alert(1)&gt; &#34; &amp;"} {
		if !strings.Contains(output, literal) {
			t.Errorf("missing %q: %s", literal, output)
		}
	}
	if strings.Contains(output, "<img") || strings.Contains(output, "<script") {
		t.Fatalf("unescaped HTML: %s", output)
	}
}

func TestWikiLinkRejectsUnsafePaths(t *testing.T) {
	s, root := testServer(t)
	for _, target := range []string{"../../outside", "javascript:alert(1)", "https://evil.test/a", "//evil.test/a", "a\\b", "a\x00b"} {
		rendered, err := s.renderMarkdown([]byte("[["+target+"|unsafe]]"), "docs/index.md")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(rendered), "href=") {
			t.Errorf("unsafe target %q rendered as a link: %s", target, rendered)
		}
	}
	// An out-of-root marker cannot influence root discovery.
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, ".obsidian")); err != nil {
		t.Fatal(err)
	}
	rendered, err := s.renderMarkdown([]byte("[[sub/next]]"), "docs/index.md")
	if err != nil {
		t.Fatal(err)
	}
	if links := wikiDestinations(t, string(rendered)); len(links) != 1 || links[0].Query().Get("path") != "docs/sub/next.md" {
		t.Fatalf("outside marker affected resolution: %s", rendered)
	}
}

func TestWikiLinksPreviewAPIAndMissingTarget(t *testing.T) {
	s, root := testServer(t)
	if err := os.MkdirAll(filepath.Join(root, "vault/.obsidian"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "vault/index.md"), []byte("[[目录/不存在|缺失文件]]"), 0600); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	c := clientFor(t, ts)
	login(t, c, ts.URL)
	response := get(t, c, ts.URL+"/api/preview?path=vault/index.md")
	defer response.Body.Close()
	var preview struct{ HTML, Content string }
	if err := json.NewDecoder(response.Body).Decode(&preview); err != nil {
		t.Fatal(err)
	}
	links := wikiDestinations(t, preview.HTML)
	if response.StatusCode != http.StatusOK || len(links) != 1 || preview.Content != "[[目录/不存在|缺失文件]]" {
		t.Fatalf("unexpected preview: %d %+v", response.StatusCode, preview)
	}
	missing := get(t, c, ts.URL+"/api/preview?"+links[0].RawQuery)
	defer missing.Body.Close()
	if missing.StatusCode != http.StatusNotFound {
		t.Fatalf("missing target status: %d", missing.StatusCode)
	}
}

func TestWikiImages(t *testing.T) {
	s, root := testServer(t)
	if err := os.MkdirAll(filepath.Join(root, "vault/.obsidian"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ source, document, wantPath, tag, label string }{
		{"[[项目/游戏/资源/概念稿.png|视觉概念稿]]", "vault/项目/游戏/索引.md", "vault/项目/游戏/资源/概念稿.png", "a", "视觉概念稿"},
		{"![[项目/游戏/资源/概念稿.png]]", "vault/项目/游戏/策划.md", "vault/项目/游戏/资源/概念稿.png", "img", "项目/游戏/资源/概念稿.png"},
		{"![[../a 100%.PNG|<图> & \"别名\"]]", "vault/docs/策划.md", "vault/a 100%.PNG", "img", "&lt;图&gt; &amp; &#34;别名&#34;"},
		{"[[/资源/a.svg|图]]", "vault/docs/策划.md", "vault/资源/a.svg", "a", "图"},
		{"![[./a.webp]]", "plain/docs/策划.md", "plain/docs/a.webp", "img", "./a.webp"},
	} {
		t.Run(tc.source, func(t *testing.T) {
			rendered, err := s.renderMarkdown([]byte(tc.source), tc.document)
			if err != nil {
				t.Fatal(err)
			}
			output := string(rendered)
			attr := "href"
			if tc.tag == "img" {
				attr = "src"
			}
			match := regexp.MustCompile(`<` + tc.tag + ` data-wikiimage="true" ` + attr + `="([^"]*)"`).FindStringSubmatch(output)
			if len(match) != 2 {
				t.Fatalf("missing image markup: %s", output)
			}
			u, err := url.Parse(html.UnescapeString(match[1]))
			if err != nil {
				t.Fatal(err)
			}
			if u.Path != "/api/media" || u.Query().Get("path") != tc.wantPath {
				t.Fatalf("wrong image destination: %s", u)
			}
			if !strings.Contains(output, tc.label) || strings.Contains(output, ".png.md") {
				t.Fatalf("incorrect output: %s", output)
			}
		})
	}
	for _, source := range []string{"![[../../outside.png]]", "[[javascript:bad.png]]", "![[//evil.test/a.png]]", "![[a\\b.png]]"} {
		rendered, err := s.renderMarkdown([]byte(source), "docs/index.md")
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(rendered), "src=") || strings.Contains(string(rendered), "href=") {
			t.Errorf("unsafe image: %s", rendered)
		}
	}
	rendered, err := s.renderMarkdown([]byte("`![[a.png]]`\n\n```\n![[a.png]]\n```\n\n![[note]] ![[note.md]] ![[a.png#^block]] ![[a.png]](ordinary.png)"), "index.md")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(rendered), "data-wikiimage") {
		t.Fatalf("converted excluded source: %s", rendered)
	}
}
