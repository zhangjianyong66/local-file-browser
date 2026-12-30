package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testServer(t *testing.T) (*server, string) {
	t.Helper()
	root := t.TempDir()
	s, err := newServer(config{root: root, password: "secret", shortcutsFile: filepath.Join(t.TempDir(), "shortcuts.json")})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.rootFS.Close(); _ = s.tmpFS.Close() })
	return s, root
}

func TestParseConfigPrecedence(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{"root":"from-file","listen":"127.0.0.1:9000","password":"file-pass","cookie_secure":false}`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := parseConfigArgs([]string{"-config", configPath, "-root", "from-flag", "-cookie-secure"}, []string{"FILE_BROWSER_PASSWORD=env-pass", "FILE_BROWSER_LISTEN=127.0.0.1:9100"})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.root != "from-flag" || cfg.listen != "127.0.0.1:9100" || cfg.password != "env-pass" || !cfg.cookieSecure {
		t.Fatalf("unexpected config: %#v", cfg)
	}
}

func TestParseConfigRejectsInvalidJSONAndBoolean(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.json")
	if err := os.WriteFile(configPath, []byte(`{"root":`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := parseConfigArgs([]string{"-config", configPath}, nil); err == nil {
		t.Fatal("expected invalid JSON error")
	}
	if err := os.WriteFile(configPath, []byte(`{"password":"pass"}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := parseConfigArgs([]string{"-config", configPath}, []string{"FILE_BROWSER_COOKIE_SECURE=maybe"}); err == nil {
		t.Fatal("expected invalid boolean error")
	}
}
func clientFor(t *testing.T, ts *httptest.Server) *http.Client {
	t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &http.Client{Jar: jar, CheckRedirect: func(r *http.Request, v []*http.Request) error { return http.ErrUseLastResponse }}
}
func login(t *testing.T, c *http.Client, base string) {
	t.Helper()
	r, err := c.Post(base+"/api/login", "application/json", strings.NewReader(`{"password":"secret"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if r.StatusCode != 200 {
		t.Fatalf("login status %d", r.StatusCode)
	}
}
func get(t *testing.T, c *http.Client, u string) *http.Response {
	t.Helper()
	r, e := c.Get(u)
	if e != nil {
		t.Fatal(e)
	}
	return r
}

func TestAuthenticationAndDirectoryListing(t *testing.T) {
	s, root := testServer(t)
	if err := os.Mkdir(filepath.Join(root, "adir"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "z.txt"), []byte("z"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".hidden"), []byte("h"), 0644); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	c := clientFor(t, ts)
	r := get(t, c, ts.URL+"/api/list")
	if r.StatusCode != 401 {
		t.Fatalf("got %d", r.StatusCode)
	}
	r.Body.Close()
	login(t, c, ts.URL)
	r = get(t, c, ts.URL+"/api/list")
	defer r.Body.Close()
	type listing struct {
		Path     string  `json:"path"`
		DiskPath string  `json:"diskPath"`
		Entries  []entry `json:"entries"`
	}
	var body listing
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body.Path != "" || body.DiskPath != s.root {
		t.Errorf("root listing path = %q, diskPath = %q, want empty path and %q", body.Path, body.DiskPath, s.root)
	}
	if len(body.Entries) != 4 || body.Entries[0].Name != "/tmp" || body.Entries[1].Name != "adir" || body.Entries[2].Name != ".hidden" {
		t.Fatalf("unexpected entries %#v", body.Entries)
	}
	if body.Entries[0].DiskPath != "" {
		t.Errorf("directory diskPath = %q", body.Entries[0].DiskPath)
	}
	for _, e := range body.Entries[2:] {
		if want := filepath.Join(s.root, e.Name); e.Path != e.Name || e.DiskPath != want {
			t.Errorf("entry %q path = %q, diskPath = %q, want %q and %q", e.Name, e.Path, e.DiskPath, e.Name, want)
		}
	}
	t.Run("linked directory", func(t *testing.T) {
		const alias = "alias dir"
		if err := os.Symlink("adir", filepath.Join(root, alias)); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		r := get(t, c, ts.URL+"/api/list?"+url.Values{"path": {alias + "/"}}.Encode())
		defer r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("status = %d", r.StatusCode)
		}
		var got listing
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatal(err)
		}
		if want := filepath.Join(s.root, alias); got.Path != alias || got.DiskPath != want {
			t.Errorf("path = %q, diskPath = %q, want %q and %q", got.Path, got.DiskPath, alias, want)
		}
	})
}

func TestSystemTmpMount(t *testing.T) {
	s, _ := testServer(t)
	dir, err := os.MkdirTemp("/tmp", "local-file-browser-test-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	if err := os.WriteFile(filepath.Join(dir, "inside.txt"), []byte("tmp contents"), 0600); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	c := clientFor(t, ts)
	login(t, c, ts.URL)
	virtual := "@tmp/" + filepath.Base(dir)

	r := get(t, c, ts.URL+"/api/list?"+url.Values{"path": {virtual}}.Encode())
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("list /tmp status = %d", r.StatusCode)
	}
	var listing struct {
		Entries  []entry `json:"entries"`
		DiskPath string  `json:"diskPath"`
	}
	if err := json.NewDecoder(r.Body).Decode(&listing); err != nil {
		t.Fatal(err)
	}
	if listing.DiskPath != dir || len(listing.Entries) != 1 || listing.Entries[0].Path != virtual+"/inside.txt" || listing.Entries[0].DiskPath != filepath.Join(dir, "inside.txt") {
		t.Fatalf("unexpected /tmp listing: %+v", listing)
	}

	diskURL := ts.URL + "/api/disk-path?" + url.Values{"path": {filepath.Join(dir, "inside.txt")}}.Encode()
	r = get(t, c, diskURL)
	defer r.Body.Close()
	var resolved struct {
		Path string `json:"path"`
		Dir  bool   `json:"dir"`
	}
	if err := json.NewDecoder(r.Body).Decode(&resolved); err != nil || r.StatusCode != http.StatusOK || resolved.Path != virtual+"/inside.txt" || resolved.Dir {
		t.Fatalf("resolved /tmp path = %+v, status %d, error %v", resolved, r.StatusCode, err)
	}
	if _, err := s.resolve("@tmp/../outside"); !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("virtual mount traversal error = %v", err)
	}
}

func TestResolveDiskPath(t *testing.T) {
	s, root := testServer(t)
	const file = "目录 空格#%/ note.txt "
	writeSearchFile(t, root, file)
	outside := s.root + "-sibling"
	writeSearchFile(t, outside, "secret.txt")
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	c := clientFor(t, ts)
	diskURL := func(absolute string) string {
		return ts.URL + "/api/disk-path?" + url.Values{"path": {absolute}}.Encode()
	}
	r := get(t, c, diskURL(s.root))
	r.Body.Close()
	if r.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d", r.StatusCode)
	}
	login(t, c, ts.URL)
	r, err := c.Post(diskURL(s.root), "text/plain", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST status = %d", r.StatusCode)
	}

	type resolved struct {
		Path string `json:"path"`
		Dir  bool   `json:"dir"`
		Name string `json:"name"`
	}
	check := func(t *testing.T, absolute string, status int, want resolved) {
		t.Helper()
		r := get(t, c, diskURL(absolute))
		defer r.Body.Close()
		if r.StatusCode != status {
			t.Fatalf("status = %d, want %d", r.StatusCode, status)
		}
		if status != http.StatusOK {
			var body struct {
				Error string `json:"error"`
			}
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Error == "" {
				t.Fatalf("error response = %+v, decode error = %v", body, err)
			}
			return
		}
		var got resolved
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil || got != want {
			t.Fatalf("response = %+v, want %+v, decode error = %v", got, want, err)
		}
	}
	separator := string(filepath.Separator)
	outsideVirtual, err := filepath.Rel("/tmp", filepath.Join(outside, "secret.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		label    string
		absolute string
		status   int
		want     resolved
	}{
		{"root", s.root + separator, 200, resolved{Dir: true, Name: filepath.Base(s.root)}},
		{"directory", filepath.Join(s.root, "目录 空格#%") + separator, 200, resolved{"目录 空格#%", true, "目录 空格#%"}},
		{"file", filepath.Join(s.root, filepath.FromSlash(file)), 200, resolved{file, false, " note.txt "}},
		{"missing", filepath.Join(s.root, "missing.txt"), 404, resolved{}},
		{"relative", file, 400, resolved{}},
		{"empty", "", 400, resolved{}},
		{"NUL", s.root + separator + "\x00", 400, resolved{}},
		{"parent segment", s.root + separator + ".." + separator + filepath.Base(s.root), 400, resolved{}},
		{"outside sibling in authorized tmp", filepath.Join(outside, "secret.txt"), 200, resolved{"@tmp/" + filepath.ToSlash(outsideVirtual), false, "secret.txt"}},
	} {
		t.Run(tc.label, func(t *testing.T) { check(t, tc.absolute, tc.status, tc.want) })
	}
	t.Run("symlinks", func(t *testing.T) {
		for _, link := range []struct{ name, target string }{
			{"file-alias.txt", filepath.FromSlash(file)},
			{"dir-alias", "目录 空格#%"},
			{"outside-link", outside},
		} {
			if err := os.Symlink(link.target, filepath.Join(root, link.name)); err != nil {
				t.Skipf("symlink unavailable: %v", err)
			}
		}
		check(t, filepath.Join(s.root, "file-alias.txt"), 200, resolved{"file-alias.txt", false, "file-alias.txt"})
		check(t, filepath.Join(s.root, "dir-alias", " note.txt "), 200, resolved{"dir-alias/ note.txt ", false, " note.txt "})
		check(t, filepath.Join(s.root, "outside-link", "secret.txt"), 403, resolved{})
	})
}

func TestStaticAppIsProtectedAndServedAfterLogin(t *testing.T) {
	s, _ := testServer(t)
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	c := clientFor(t, ts)
	r := get(t, c, ts.URL+"/")
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/login.html?return=%2F" {
		t.Fatalf("unexpected unauthenticated response: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	r.Body.Close()
	r = get(t, c, ts.URL+"/login.html")
	if r.StatusCode != http.StatusOK {
		t.Fatalf("login page status %d", r.StatusCode)
	}
	r.Body.Close()
	r = get(t, c, ts.URL+"/style.css")
	if r.StatusCode != http.StatusOK {
		t.Fatalf("login stylesheet status %d", r.StatusCode)
	}
	r.Body.Close()
	r = get(t, c, ts.URL+"/app.js")
	if r.StatusCode != http.StatusSeeOther || r.Header.Get("Location") != "/login.html" {
		t.Fatalf("unexpected unauthenticated app script response: %d %q", r.StatusCode, r.Header.Get("Location"))
	}
	r.Body.Close()
	login(t, c, ts.URL)
	r = get(t, c, ts.URL+"/")
	defer r.Body.Close()
	body, err := io.ReadAll(r.Body)
	if err != nil || r.StatusCode != http.StatusOK || !strings.Contains(string(body), "本地文件浏览器") || !strings.Contains(string(body), `href="/style.css"`) || !strings.Contains(string(body), `src="/app.js"`) {
		t.Fatalf("static app response: %d %v %q", r.StatusCode, err, body)
	}
	r = get(t, c, ts.URL+"/app.js")
	defer r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("authenticated app script status %d", r.StatusCode)
	}
	r = get(t, c, ts.URL+"/markdown.html")
	defer r.Body.Close()
	body, err = io.ReadAll(r.Body)
	if err != nil || r.StatusCode != http.StatusOK || !strings.Contains(string(body), "Markdown 预览") {
		t.Fatalf("markdown reader response: %d %v", r.StatusCode, err)
	}
}

func TestDirectoryLoginReturn(t *testing.T) {
	s, _ := testServer(t)
	for _, page := range []string{"/", "/index.html"} {
		directory := "中文 空格#%/子目录"
		request := httptest.NewRequest(http.MethodGet, page+"?"+url.Values{"path": {directory}, "unused": {"ignored"}}.Encode(), nil)
		response := httptest.NewRecorder()
		s.routes().ServeHTTP(response, request)
		redirect, err := url.Parse(response.Header().Get("Location"))
		if err != nil || response.Code != http.StatusSeeOther || redirect.Path != "/login.html" {
			t.Fatalf("unexpected login redirect: %d %q %v", response.Code, response.Header().Get("Location"), err)
		}
		returned, err := url.Parse(redirect.Query().Get("return"))
		if err != nil || returned.Path != "/" || returned.Query().Get("path") != directory || returned.Query().Has("unused") {
			t.Fatalf("unexpected return directory: %q %v", redirect.Query().Get("return"), err)
		}
	}
	response := httptest.NewRecorder()
	s.routes().ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/overflow-fix.css", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("login overflow stylesheet status %d", response.Code)
	}
}
func TestRejectsOutsideSymlink(t *testing.T) {
	s, root := testServer(t)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret"), []byte("no"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	c := clientFor(t, ts)
	login(t, c, ts.URL)
	r := get(t, c, ts.URL+"/api/download?path=escape/secret")
	defer r.Body.Close()
	if r.StatusCode != 403 {
		t.Fatalf("got %d", r.StatusCode)
	}
}

func TestRejectsOutsideSymlinkAsUploadDestination(t *testing.T) {
	s, root := testServer(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	c := clientFor(t, ts)
	login(t, c, ts.URL)

	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	p, err := mw.CreateFormFile("file", "new.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Write([]byte("content")); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	r, err := c.Post(ts.URL+"/api/upload?path=escape", mw.FormDataContentType(), &b)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if r.StatusCode != http.StatusForbidden {
		t.Fatalf("got %d", r.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(outside, "new.txt")); !os.IsNotExist(err) {
		t.Fatalf("upload escaped root: %v", err)
	}
}

func TestRootHandleResistsRootReplacement(t *testing.T) {
	s, root := testServer(t)
	if err := os.WriteFile(filepath.Join(root, "inside.txt"), []byte("inside"), 0600); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	movedRoot := filepath.Join(filepath.Dir(root), "moved-root")
	if err := os.Rename(root, movedRoot); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, root); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}

	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	c := clientFor(t, ts)
	login(t, c, ts.URL)
	r := get(t, c, ts.URL+"/api/download?path=inside.txt")
	body, err := io.ReadAll(r.Body)
	r.Body.Close()
	if err != nil || r.StatusCode != http.StatusOK || string(body) != "inside" {
		t.Fatalf("inside response: %d %v %q", r.StatusCode, err, body)
	}
	r = get(t, c, ts.URL+"/api/download?path=secret.txt")
	defer r.Body.Close()
	if r.StatusCode != http.StatusNotFound {
		t.Fatalf("outside response: %d", r.StatusCode)
	}
}

func TestUploadConflictDoesNotOverwrite(t *testing.T) {
	s, root := testServer(t)
	if err := os.WriteFile(filepath.Join(root, "present.txt"), []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	c := clientFor(t, ts)
	login(t, c, ts.URL)
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	p, _ := mw.CreateFormFile("file", "present.txt")
	_, _ = p.Write([]byte("replacement"))
	_ = mw.Close()
	r, err := c.Post(ts.URL+"/api/upload", mw.FormDataContentType(), &b)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Body.Close()
	if r.StatusCode != 409 {
		t.Fatalf("got %d", r.StatusCode)
	}
	data, err := os.ReadFile(filepath.Join(root, "present.txt"))
	if err != nil || string(data) != "original" {
		t.Fatalf("overwrite: %q %v", data, err)
	}
}
func TestTextPreviewAndLargeFile(t *testing.T) {
	s, root := testServer(t)
	if err := os.WriteFile(filepath.Join(root, "note.txt"), []byte("one\ntwo\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte("# Project\n\n说明内容\n\n| 名称 | 状态 |\n| --- | --- |\n| 浏览器 | 正常 |\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "unsafe.md"), []byte("# Safe\n\n<script>alert(1)</script>\n[bad](javascript:alert(1))\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "README"), []byte("no extension\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "settings.conf"), []byte("name=文件浏览器\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "binary.txt"), []byte{'a', 0, 'b'}, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "control.dat"), []byte{'a', 1, 'b'}, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "large.txt"), bytes.Repeat([]byte("x"), maxPreviewBytes+1), 0644); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	c := clientFor(t, ts)
	login(t, c, ts.URL)
	r := get(t, c, ts.URL+"/api/preview?path=note.txt")
	defer r.Body.Close()
	var p struct {
		Characters, Lines int
		Truncated         bool
	}
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		t.Fatal(err)
	}
	if p.Characters != 8 || p.Lines != 2 || p.Truncated {
		t.Fatalf("preview %#v", p)
	}
	r = get(t, c, ts.URL+"/api/info?path=README.md")
	var info fileInfo
	if err := json.NewDecoder(r.Body).Decode(&info); err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if info.Preview != "markdown" {
		t.Fatalf("markdown preview kind: %#v", info)
	}
	r = get(t, c, ts.URL+"/api/preview?path=README.md")
	var markdown struct {
		Content   string
		HTML      string `json:"html"`
		Truncated bool
	}
	if err := json.NewDecoder(r.Body).Decode(&markdown); err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if markdown.Truncated || !strings.Contains(markdown.Content, "# Project") || !strings.Contains(markdown.HTML, "<h1") || !strings.Contains(markdown.HTML, "<table>") {
		t.Fatalf("markdown preview: %#v", markdown)
	}
	r = get(t, c, ts.URL+"/api/preview?path=unsafe.md")
	var unsafe struct {
		HTML string `json:"html"`
	}
	if err := json.NewDecoder(r.Body).Decode(&unsafe); err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if strings.Contains(unsafe.HTML, "<script") || strings.Contains(unsafe.HTML, "javascript:") {
		t.Fatalf("unsafe markdown rendered: %s", unsafe.HTML)
	}
	for _, name := range []string{"README", "settings.conf"} {
		r = get(t, c, ts.URL+"/api/info?path="+name)
		var info fileInfo
		if err := json.NewDecoder(r.Body).Decode(&info); err != nil {
			r.Body.Close()
			t.Fatal(err)
		}
		r.Body.Close()
		if info.Preview != "text" {
			t.Fatalf("%s preview kind %q", name, info.Preview)
		}
		r = get(t, c, ts.URL+"/api/preview?path="+name)
		if r.StatusCode != http.StatusOK {
			r.Body.Close()
			t.Fatalf("%s preview status %d", name, r.StatusCode)
		}
		r.Body.Close()
	}
	for _, name := range []string{"binary.txt", "control.dat"} {
		r = get(t, c, ts.URL+"/api/info?path="+name)
		var binaryInfo fileInfo
		if err := json.NewDecoder(r.Body).Decode(&binaryInfo); err != nil {
			r.Body.Close()
			t.Fatal(err)
		}
		r.Body.Close()
		if binaryInfo.Preview != "other" {
			t.Fatalf("%s preview kind %q", name, binaryInfo.Preview)
		}
		r = get(t, c, ts.URL+"/api/preview?path="+name)
		if r.StatusCode != http.StatusUnsupportedMediaType {
			r.Body.Close()
			t.Fatalf("%s preview status %d", name, r.StatusCode)
		}
		r.Body.Close()
	}
	r = get(t, c, ts.URL+"/api/preview?path=large.txt")
	defer r.Body.Close()
	var l struct{ Truncated bool }
	if err := json.NewDecoder(r.Body).Decode(&l); err != nil {
		t.Fatal(err)
	}
	if !l.Truncated {
		t.Fatal("large file was not truncated")
	}
}
func TestCleanRelative(t *testing.T) {
	for _, p := range []string{"../x", "/tmp/x", "a\\b"} {
		if _, err := cleanRelative(p); err == nil {
			t.Fatalf("accepted %q", p)
		}
	}
	if got, err := cleanRelative("a/../b"); err != nil || got != "b" {
		t.Fatalf("got %q %v", got, err)
	}
}

func TestHTMLPreviewResourcesAndIsolation(t *testing.T) {
	s, root := testServer(t)
	dir := "中文 空格#%?"
	if err := os.Mkdir(filepath.Join(root, dir), 0700); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		dir + "/PAGE.HTM":  `<link rel="stylesheet" href="style.css"><script src="app.js"></script><img src="image.svg">`,
		dir + "/style.css": "body { color: red; }", dir + "/app.js": "document.title = 'loaded';", dir + "/image.svg": `<svg xmlns="http://www.w3.org/2000/svg"/>`,
	}
	for name, data := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	c := clientFor(t, ts)
	endpoint := ts.URL + "/api/html-preview?" + url.Values{"path": {dir + "/PAGE.HTM"}}.Encode()
	r := get(t, c, endpoint)
	if r.StatusCode != 401 {
		t.Fatalf("unauthenticated preview: %d", r.StatusCode)
	}
	r.Body.Close()
	login(t, c, ts.URL)
	r = get(t, c, endpoint)
	var result struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	previewURL, err := url.Parse(ts.URL + result.URL)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(previewURL.Path, dir+"/PAGE.HTM") {
		t.Fatalf("path round trip: %s", previewURL.Path)
	}
	cookie := c.Jar.Cookies(previewURL)[0]
	if strings.Contains(result.URL, cookie.Value) {
		t.Fatal("preview URL leaked management session")
	}
	for name, wantType := range map[string]string{"PAGE.HTM": "text/html", "style.css": "text/css", "app.js": "javascript", "image.svg": "image/svg+xml"} {
		u := previewURL.ResolveReference(&url.URL{Path: name})
		// An opaque sandbox cannot rely on login cookies: resources use only the read token.
		r = get(t, http.DefaultClient, u.String())
		body, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode != 200 || string(body) != files[dir+"/"+name] {
			t.Fatalf("resource %s: status %d, body %s", name, r.StatusCode, body)
		}
		if !strings.Contains(r.Header.Get("Content-Type"), wantType) {
			t.Fatalf("MIME %s: %s", name, r.Header.Get("Content-Type"))
		}
		csp := r.Header.Get("Content-Security-Policy")
		if !strings.Contains(csp, "sandbox allow-scripts;") || strings.Contains(csp, "allow-same-origin") || !strings.Contains(csp, "connect-src 'none'") || !strings.Contains(csp, "form-action 'none'") {
			t.Fatalf("unsafe CSP: %s", csp)
		}
		if r.Header.Get("X-Content-Type-Options") != "nosniff" || r.Header.Get("Referrer-Policy") != "no-referrer" || r.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("missing resource protection headers")
		}
	}
	// Preview token is not a login cookie and cannot read management APIs.
	token := strings.Split(strings.TrimPrefix(result.URL, "/html-files/"), "/")[0]
	req, _ := http.NewRequest("GET", ts.URL+"/api/list", nil)
	req.AddCookie(&http.Cookie{Name: "file_browser_session", Value: token})
	r, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if r.StatusCode != 401 {
		t.Fatalf("preview token accepted by API: %d", r.StatusCode)
	}
	r.Body.Close()
	for _, route := range []string{"/api/list", "/api/logout", "/api/html-preview?path=x"} {
		req, _ := http.NewRequest("GET", ts.URL+route, nil)
		req.Header.Set("Origin", "null")
		r, err = c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if r.StatusCode != 403 {
			t.Fatalf("opaque origin reached %s: %d", route, r.StatusCode)
		}
		r.Body.Close()
	}
	// Navigation from another site must not authorize an API, while ordinary
	// links to the browser UI remain usable with a valid login.
	for _, tc := range []struct {
		path   string
		status int
	}{{"/api/list", 403}, {"/api/download?path=" + url.QueryEscape(dir+"/PAGE.HTM"), 403}, {"/", 200}} {
		req, _ := http.NewRequest(http.MethodGet, ts.URL+tc.path, nil)
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		r, err = c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != tc.status {
			t.Fatalf("cross-site navigation %s: %d, want %d", tc.path, r.StatusCode, tc.status)
		}
	}
	r, err = c.Post(ts.URL+"/api/logout", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	r = get(t, http.DefaultClient, previewURL.String())
	if r.StatusCode != 401 {
		t.Fatalf("preview survived logout: %d", r.StatusCode)
	}
	r.Body.Close()
}

func TestHTMLPreviewPathAndMethodBoundaries(t *testing.T) {
	s, root := testServer(t)
	if err := os.WriteFile(filepath.Join(root, "small.txt"), []byte("text"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "page.html"), []byte("<h1>hello</h1>"), 0600); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.html"), []byte("secret"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	c := clientFor(t, ts)
	login(t, c, ts.URL)
	r := get(t, c, ts.URL+"/api/html-preview?path=page.html")
	var result struct {
		URL string `json:"url"`
	}
	json.NewDecoder(r.Body).Decode(&result)
	r.Body.Close()
	// Resource queries never select another file, and HEAD carries no body.
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		req, _ := http.NewRequest(method, ts.URL+result.URL+"?path=missing.html&v=1", nil)
		r, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(r.Body)
		r.Body.Close()
		if err != nil || r.StatusCode != 200 || (method == http.MethodHead && len(body) != 0) || (method == http.MethodGet && string(body) != "<h1>hello</h1>") {
			t.Fatalf("resource %s with query: status %d, body %q, error %v", method, r.StatusCode, body, err)
		}
	}
	for _, tc := range []struct {
		path   string
		status int
	}{{"/html-files/invalid/page.html", 401}, {"/html-files/missing", 401}, {"/api/html-preview?path=small.txt", 415}} {
		r = get(t, c, ts.URL+tc.path)
		r.Body.Close()
		if r.StatusCode != tc.status {
			t.Fatalf("preview boundary %s: %d, want %d", tc.path, r.StatusCode, tc.status)
		}
	}
	prefix := result.URL[:strings.LastIndex(result.URL, "/")+1]
	for _, tc := range []struct {
		path   string
		status int
	}{
		{"escape/secret.html", 403}, {"%2e%2e%2fsecret.html", 403}, {"%2fsecret.html", 403}, {"missing.html", 404}, {".", 400},
	} {
		// Encoded dots keep ServeMux from normalizing before root-bound validation.
		resource := prefix + tc.path
		if tc.path == "." {
			resource = prefix + "%2e"
		}
		r = get(t, http.DefaultClient, ts.URL+resource)
		if r.StatusCode != tc.status {
			t.Errorf("resource %s: %d, want %d", tc.path, r.StatusCode, tc.status)
		}
		r.Body.Close()
	}
	req, _ := http.NewRequest("POST", ts.URL+result.URL, strings.NewReader("changed"))
	r, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if r.StatusCode != 405 {
		t.Fatalf("resource POST: %d", r.StatusCode)
	}
	r.Body.Close()
	data, _ := os.ReadFile(filepath.Join(root, "page.html"))
	if string(data) != "<h1>hello</h1>" {
		t.Fatal("preview wrote file")
	}
	s.sessions.mu.Lock()
	for id := range s.sessions.sessions {
		s.sessions.sessions[id] = time.Now().Add(-time.Minute)
	}
	s.sessions.mu.Unlock()
	r = get(t, http.DefaultClient, ts.URL+result.URL)
	if r.StatusCode != 401 {
		t.Fatalf("expired session preview: %d", r.StatusCode)
	}
	r.Body.Close()
}

func TestMediaSVGSandbox(t *testing.T) {
	s, root := testServer(t)
	for _, name := range []string{"image.svg", "upper.SVG", "image.png"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("image"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	c := clientFor(t, ts)
	unauthenticated := get(t, c, ts.URL+"/api/media?path=image.svg")
	unauthenticated.Body.Close()
	if unauthenticated.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated SVG status: %d", unauthenticated.StatusCode)
	}
	login(t, c, ts.URL)
	for _, name := range []string{"image.svg", "upper.SVG", "image.png"} {
		response := get(t, c, ts.URL+"/api/media?path="+name)
		response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("%s: %d", name, response.StatusCode)
		}
		csp := response.Header.Get("Content-Security-Policy")
		if strings.EqualFold(filepath.Ext(name), ".svg") {
			if csp != "sandbox; script-src 'none'" {
				t.Errorf("SVG isolation missing: %q", csp)
			}
		} else if csp != "" {
			t.Errorf("non-SVG media changed: %q", csp)
		}
	}
}
