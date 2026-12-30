package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func shortcutCall(t *testing.T, client *http.Client, base, method, body string, status int) shortcutSnapshot {
	t.Helper()
	req, err := http.NewRequest(method, base+"/api/shortcuts", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(res.Body)
	if res.StatusCode != status {
		t.Fatalf("%s %s: got %d want %d: %s", method, body, res.StatusCode, status, data)
	}
	var snapshot shortcutSnapshot
	if status == 200 {
		if res.Header.Get("Cache-Control") != "no-store" {
			t.Fatal("shortcut response must not be cached")
		}
		if err := json.Unmarshal(data, &snapshot); err != nil {
			t.Fatal(err)
		}
		if snapshot.Entries == nil {
			t.Fatal("entries must be an array")
		}
	}
	return snapshot
}

func TestShortcutsLifecycleAndPersistence(t *testing.T) {
	s, root := testServer(t)
	for _, dir := range []string{"one/同名 # %", "two/同名 # %"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	client := clientFor(t, ts)
	login(t, client, ts.URL)
	snapshot := shortcutCall(t, client, ts.URL, "GET", "", 200)
	if snapshot.Revision != 0 || len(snapshot.Entries) != 0 {
		t.Fatal(snapshot)
	}
	snapshot = shortcutCall(t, client, ts.URL, "POST", `{"revision":0,"action":"add","path":"one/同名 # %"}`, 200)
	if snapshot.Revision != 1 || snapshot.Entries[0].Name != "同名 # %" {
		t.Fatal(snapshot)
	}
	snapshot = shortcutCall(t, client, ts.URL, "POST", `{"revision":1,"action":"add","path":"one/./同名 # %","name":"ignored"}`, 200)
	if snapshot.Revision != 1 || len(snapshot.Entries) != 1 || snapshot.Entries[0].Name != "同名 # %" {
		t.Fatal(snapshot)
	}
	snapshot = shortcutCall(t, client, ts.URL, "POST", `{"revision":1,"action":"add","path":"two/同名 # %"}`, 200)
	if len(snapshot.Entries) != 2 {
		t.Fatal(snapshot)
	}
	snapshot = shortcutCall(t, client, ts.URL, "POST", `{"revision":2,"action":"move","path":"two/同名 # %","direction":"up"}`, 200)
	if snapshot.Entries[0].Path != "two/同名 # %" {
		t.Fatal(snapshot)
	}
	snapshot = shortcutCall(t, client, ts.URL, "POST", `{"revision":3,"action":"move","path":"two/同名 # %","direction":"up"}`, 200)
	if snapshot.Revision != 3 {
		t.Fatal("boundary move changed revision")
	}
	if err := os.RemoveAll(filepath.Join(root, "two")); err != nil {
		t.Fatal(err)
	}
	snapshot = shortcutCall(t, client, ts.URL, "POST", `{"revision":3,"action":"rename","path":"two/同名 # %","name":"  <工作> & 资料  "}`, 200)
	if snapshot.Entries[0].Name != "<工作> & 资料" {
		t.Fatal(snapshot)
	}
	other, err := newServer(config{root: root, password: "secret", shortcutsFile: s.shortcuts.file})
	if err != nil {
		t.Fatal(err)
	}
	defer other.rootFS.Close()
	defer other.tmpFS.Close()
	otherTS := httptest.NewServer(other.routes())
	defer otherTS.Close()
	otherClient := clientFor(t, otherTS)
	login(t, otherClient, otherTS.URL)
	restored := shortcutCall(t, otherClient, otherTS.URL, "GET", "", 200)
	if fmt.Sprint(restored) != fmt.Sprint(snapshot) {
		t.Fatalf("restart lost state: %v != %v", restored, snapshot)
	}
	info, err := os.Stat(s.shortcuts.file)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatal(info.Mode())
	}
	shortcutCall(t, client, ts.URL, "POST", `{"revision":3,"action":"remove","path":"two/同名 # %"}`, 409)
	snapshot = shortcutCall(t, client, ts.URL, "POST", `{"revision":4,"action":"remove","path":"two/同名 # %"}`, 200)
	if len(snapshot.Entries) != 1 {
		t.Fatal(snapshot)
	}
	snapshot = shortcutCall(t, client, ts.URL, "POST", `{"revision":5,"action":"add","path":""}`, 200)
	if snapshot.Entries[1].Name != "根目录" {
		t.Fatal(snapshot)
	}
}

func TestShortcutsValidationAndAuthentication(t *testing.T) {
	s, root := testServer(t)
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(root, "outside")); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	client := clientFor(t, ts)
	shortcutCall(t, client, ts.URL, "GET", "", 401)
	shortcutCall(t, client, ts.URL, "POST", `{"revision":0,"action":"add","path":""}`, 401)
	login(t, client, ts.URL)
	for _, tc := range []struct {
		body   string
		status int
	}{
		{`{"revision":0,"action":"add","path":"../outside"}`, 403},
		{`{"revision":0,"action":"add","path":"/tmp"}`, 403},
		{`{"revision":0,"action":"add","path":"outside"}`, 403},
		{`{"revision":0,"action":"add","path":"file.txt"}`, 400},
		{`{"revision":0,"action":"add","path":"missing"}`, 404},
		{`{"revision":0,"action":"add","path":"","name":" "}`, 400},
		{`{"revision":0,"action":"add","path":"","name":"bad\nname"}`, 400},
		{`{"revision":0,"action":"add","path":"\u0000"}`, 400},
		{`{"revision":0,"action":"rename","path":"missing","name":"ok"}`, 404},
		{`{"revision":0,"action":"unknown","path":""}`, 400},
		{`{"revision":-1,"action":"add","path":""}`, 400},
		{`{"revision":0,"action":"add"}`, 400},
		{`{"action":"add","path":""}`, 400},
		{`null`, 400},
		{`{} {}`, 400},
		{`{"revision":0,"action":"add","path":"","extra":1}`, 400},
		{`{"revision":0,"action":"add","path":"","name":"` + strings.Repeat("名", 201) + `"}`, 400},
		{`{"revision":0,"action":"add","path":"` + strings.Repeat("a", 4097) + `"}`, 400},
		{`{"revision":0,"action":"add","path":"","name":"` + strings.Repeat("a", maxShortcutRequest) + `"}`, 413},
	} {
		shortcutCall(t, client, ts.URL, "POST", tc.body, tc.status)
	}
	shortcutCall(t, client, ts.URL, "DELETE", "", 405)
	for _, header := range []struct{ key, value string }{{"Origin", "null"}, {"Sec-Fetch-Site", "cross-site"}} {
		req, _ := http.NewRequest("GET", ts.URL+"/api/shortcuts", nil)
		req.Header.Set(header.key, header.value)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 403 {
			t.Fatal(res.StatusCode)
		}
	}
	snapshot := shortcutCall(t, client, ts.URL, "POST", `{"revision":0,"action":"add","path":""}`, 200)
	if snapshot.Revision != 1 {
		t.Fatal(snapshot)
	}
	shortcutCall(t, client, ts.URL, "POST", `{"revision":1,"action":"move","path":"","direction":"sideways"}`, 400)
	// A preview credential is never a management credential.
	s.sessions.mu.Lock()
	s.sessions.previewTokens["preview-only"] = "not-a-session"
	s.sessions.mu.Unlock()
	shortcutCall(t, http.DefaultClient, ts.URL+"", "GET", "", 401)
	req, _ := http.NewRequest("GET", ts.URL+"/api/shortcuts?token=preview-only", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 401 {
		t.Fatal(res.StatusCode)
	}
}

func TestShortcutsCorruptAndUnavailableStorage(t *testing.T) {
	s, root := testServer(t)
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	client := clientFor(t, ts)
	login(t, client, ts.URL)
	for _, data := range []string{`bad json`, `{"version":2,"revision":0,"entries":[]}`, `{"version":1,"revision":0,"entries":null}`, `{"version":1,"revision":0,"entries":[{"path":"../out","name":"out"}]}`, `{"version":1,"revision":0,"entries":[{"path":"","name":"root"},{"path":"","name":"root"}]}`, strings.Repeat(" ", maxShortcutFile+1)} {
		if err := os.WriteFile(s.shortcuts.file, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		shortcutCall(t, client, ts.URL, "GET", "", 500)
		shortcutCall(t, client, ts.URL, "POST", `{"revision":0,"action":"add","path":""}`, 500)
		after, err := os.ReadFile(s.shortcuts.file)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(after, []byte(data)) {
			t.Fatal("corrupt storage overwritten")
		}
	}
	if err := os.Remove(s.shortcuts.file); err != nil {
		t.Fatal(err)
	}
	// /proc permits neither directory creation nor temporary writes, even for root.
	s.shortcuts.file = "/proc/local-file-browser-shortcut-test/shortcuts.json"
	shortcutCall(t, client, ts.URL, "POST", `{"revision":0,"action":"add","path":""}`, 500)
	snapshot := shortcutCall(t, client, ts.URL, "GET", "", 200)
	if snapshot.Revision != 0 || len(snapshot.Entries) != 0 {
		t.Fatal(snapshot)
	}
	res := get(t, client, ts.URL+"/api/list")
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatal("storage failure blocked browsing", root)
	}
}

func TestShortcutsConcurrentRevision(t *testing.T) {
	s, _ := testServer(t)
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	client := clientFor(t, ts)
	login(t, client, ts.URL)
	var wg sync.WaitGroup
	statuses := make(chan int, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res, err := client.Post(ts.URL+"/api/shortcuts", "application/json", strings.NewReader(`{"revision":0,"action":"add","path":""}`))
			if err != nil {
				statuses <- 0
				return
			}
			res.Body.Close()
			statuses <- res.StatusCode
		}()
	}
	wg.Wait()
	close(statuses)
	counts := map[int]int{}
	for code := range statuses {
		counts[code]++
	}
	if counts[200] != 1 || counts[409] != 1 {
		t.Fatal(counts)
	}
}

func TestShortcutConfigurationAndDefaults(t *testing.T) {
	configPath := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(configPath, []byte(`{"password":"secret","shortcuts_file":"from-file"}`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args, env []string
		want      string
	}{
		{[]string{"-config", configPath}, nil, "from-file"},
		{[]string{"-config", configPath}, []string{"FILE_BROWSER_SHORTCUTS_FILE=from-env"}, "from-env"},
		{[]string{"-config", configPath, "-shortcuts-file", "from-flag"}, []string{"FILE_BROWSER_SHORTCUTS_FILE=from-env"}, "from-flag"},
	} {
		cfg, err := parseConfigArgs(tc.args, tc.env)
		if err != nil {
			t.Fatal(err)
		}
		if cfg.shortcutsFile != tc.want {
			t.Fatal(cfg.shortcutsFile, tc.want)
		}
	}
	a, err := shortcutFilePath("", "/first")
	if err != nil {
		t.Fatal(err)
	}
	b, err := shortcutFilePath("", "/second")
	if err != nil {
		t.Fatal(err)
	}
	if a == b || !filepath.IsAbs(a) {
		t.Fatal(a, b)
	}
}

func TestShortcutCollectionLimit(t *testing.T) {
	s, _ := testServer(t)
	entries := make([]shortcut, maxShortcuts)
	for i := range entries {
		entries[i] = shortcut{Path: fmt.Sprintf("missing-%d", i), Name: "Saved directory"}
	}
	if err := s.shortcuts.write(shortcutSnapshot{Revision: 7, Entries: entries}); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s.routes())
	defer ts.Close()
	client := clientFor(t, ts)
	login(t, client, ts.URL)
	shortcutCall(t, client, ts.URL, "POST", `{"revision":7,"action":"add","path":""}`, 400)
	unchanged := shortcutCall(t, client, ts.URL, "GET", "", 200)
	if unchanged.Revision != 7 || len(unchanged.Entries) != maxShortcuts {
		t.Fatal("failed mutation changed saved data")
	}
	// Existing invalid targets still support management and idempotent adds.
	shortcutCall(t, client, ts.URL, "POST", `{"revision":7,"action":"add","path":"missing-0"}`, 200)
	shortcutCall(t, client, ts.URL, "POST", `{"revision":7,"action":"move","path":"missing-199","direction":"down"}`, 200)
	shortcutCall(t, client, ts.URL, "POST", `{"revision":7,"action":"remove","path":"missing-199"}`, 200)
}
