package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"
)

const (
	maxShortcuts        = 200
	maxShortcutName     = 200
	maxShortcutPath     = 4096
	maxShortcutFile     = 2 << 20
	maxShortcutRequest  = 32 << 10
	maxShortcutRevision = uint64(1<<53 - 1)
)

type shortcut struct {
	Path string `json:"path"`
	Name string `json:"name"`
}

type shortcutSnapshot struct {
	Revision uint64     `json:"revision"`
	Entries  []shortcut `json:"entries"`
}

type shortcutDocument struct {
	Version int `json:"version"`
	shortcutSnapshot
}

type shortcutStore struct {
	mu      sync.Mutex
	file    string
	pathErr error
}

func shortcutFilePath(configured, root string) (string, error) {
	if configured != "" {
		return filepath.Abs(configured)
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "local-file-browser", "shortcuts", fmt.Sprintf("%x.json", sha256.Sum256([]byte(root)))), nil
}

func shortcutPath(value string) (string, error) {
	if len(value) > maxShortcutPath || !utf8.ValidString(value) || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return "", errors.New("invalid shortcut path")
	}
	rel, err := cleanRelative(value)
	if rel == "." {
		rel = ""
	}
	return rel, err
}

func validShortcutName(value string) bool {
	return value != "" && value == strings.TrimSpace(value) && utf8.ValidString(value) && utf8.RuneCountInString(value) <= maxShortcutName && strings.IndexFunc(value, unicode.IsControl) < 0
}

func (s *shortcutStore) read() (shortcutSnapshot, error) {
	empty := shortcutSnapshot{Entries: []shortcut{}}
	if s.pathErr != nil {
		return empty, s.pathErr
	}
	f, err := os.Open(s.file)
	if errors.Is(err, os.ErrNotExist) {
		return empty, nil
	}
	if err != nil {
		return empty, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxShortcutFile+1))
	if err != nil {
		return empty, err
	}
	if len(data) > maxShortcutFile {
		return empty, errors.New("shortcut file too large")
	}
	var doc shortcutDocument
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&doc); err != nil {
		return empty, err
	}
	if decoder.Decode(new(any)) != io.EOF {
		return empty, errors.New("trailing shortcut data")
	}
	if doc.Version != 1 || doc.Entries == nil || len(doc.Entries) > maxShortcuts || doc.Revision > maxShortcutRevision {
		return empty, errors.New("invalid shortcut document")
	}
	seen := make(map[string]bool)
	for _, entry := range doc.Entries {
		canonical, err := shortcutPath(entry.Path)
		if err != nil || canonical != entry.Path || seen[entry.Path] || !validShortcutName(entry.Name) {
			return empty, errors.New("invalid shortcut entry")
		}
		seen[entry.Path] = true
	}
	return doc.shortcutSnapshot, nil
}

func (s *shortcutStore) write(snapshot shortcutSnapshot) error {
	dir := filepath.Dir(s.file)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".shortcuts-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if err = f.Chmod(0600); err == nil {
		err = json.NewEncoder(f).Encode(shortcutDocument{Version: 1, shortcutSnapshot: snapshot})
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), s.file)
}

func (s *server) directoryShortcuts(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		w.Header().Set("Allow", "GET, POST")
		writeError(w, 405, "GET or POST required")
		return
	}
	var command struct {
		Revision  *uint64 `json:"revision"`
		Action    string  `json:"action"`
		Path      *string `json:"path"`
		Name      *string `json:"name"`
		Direction string  `json:"direction"`
	}
	if r.Method == http.MethodPost {
		body := http.MaxBytesReader(w, r.Body, maxShortcutRequest)
		decoder := json.NewDecoder(body)
		decoder.DisallowUnknownFields()
		err := decoder.Decode(&command)
		if err == nil {
			err = decoder.Decode(new(any))
			if err == io.EOF {
				err = nil
			} else if err == nil {
				err = errors.New("trailing request data")
			}
		}
		if err != nil {
			var tooLarge *http.MaxBytesError
			if errors.As(err, &tooLarge) {
				writeError(w, 413, "shortcut request too large")
			} else {
				writeError(w, 400, "invalid shortcut request")
			}
			return
		}
		if command.Revision == nil || command.Path == nil || *command.Revision > maxShortcutRevision {
			writeError(w, 400, "shortcut revision and path required")
			return
		}
	}
	s.shortcuts.mu.Lock()
	defer s.shortcuts.mu.Unlock()
	snapshot, err := s.shortcuts.read()
	if err != nil {
		writeError(w, 500, "无法读取快捷路径，请检查收藏存储后重试")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, 200, snapshot)
		return
	}
	if *command.Revision != snapshot.Revision {
		writeError(w, 409, "快捷路径已在其他设备更新，请刷新后重试")
		return
	}
	rel, err := shortcutPath(*command.Path)
	if err != nil {
		writePathError(w, err)
		return
	}
	index := -1
	for i, entry := range snapshot.Entries {
		if entry.Path == rel {
			index = i
			break
		}
	}
	changed := false
	switch command.Action {
	case "add":
		if index >= 0 {
			break
		}
		filePath := rel
		if filePath == "" {
			filePath = "."
		}
		f, err := s.rootFS.Open(filePath)
		if err != nil {
			writePathError(w, err)
			return
		}
		info, statErr := f.Stat()
		_ = f.Close()
		if statErr != nil {
			writePathError(w, statErr)
			return
		}
		if !info.IsDir() {
			writeError(w, 400, "只能收藏目录")
			return
		}
		name := path.Base(rel)
		if rel == "" {
			name = "根目录"
		}
		if command.Name != nil {
			name = strings.TrimSpace(*command.Name)
		}
		if !validShortcutName(name) {
			writeError(w, 400, "收藏名称须为 1 至 200 个字符且不能包含控制字符")
			return
		}
		if len(snapshot.Entries) >= maxShortcuts {
			writeError(w, 400, "最多收藏 200 个目录")
			return
		}
		snapshot.Entries = append(snapshot.Entries, shortcut{Path: rel, Name: name})
		changed = true
	case "rename", "remove", "move":
		if index < 0 {
			writeError(w, 404, "收藏不存在")
			return
		}
		switch command.Action {
		case "rename":
			if command.Name == nil || !validShortcutName(strings.TrimSpace(*command.Name)) {
				writeError(w, 400, "收藏名称须为 1 至 200 个字符且不能包含控制字符")
				return
			}
			name := strings.TrimSpace(*command.Name)
			changed = name != snapshot.Entries[index].Name
			snapshot.Entries[index].Name = name
		case "remove":
			snapshot.Entries = append(snapshot.Entries[:index], snapshot.Entries[index+1:]...)
			changed = true
		case "move":
			other := index
			if command.Direction == "up" {
				other--
			} else if command.Direction == "down" {
				other++
			} else {
				writeError(w, 400, "invalid move direction")
				return
			}
			if other >= 0 && other < len(snapshot.Entries) {
				snapshot.Entries[index], snapshot.Entries[other] = snapshot.Entries[other], snapshot.Entries[index]
				changed = true
			}
		}
	default:
		writeError(w, 400, "invalid shortcut action")
		return
	}
	if changed {
		if snapshot.Revision == maxShortcutRevision {
			writeError(w, 500, "快捷路径版本已达到上限")
			return
		}
		snapshot.Revision++
		if err := s.shortcuts.write(snapshot); err != nil {
			writeError(w, 500, "无法保存快捷路径，请检查收藏存储后重试")
			return
		}
	}
	writeJSON(w, 200, snapshot)
}
