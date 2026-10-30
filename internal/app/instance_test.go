package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestRunningInstance(t *testing.T) {
	const otherPID = 999999
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "app": "Kleos Studio", "pid": otherPID})
	}))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), "kleos.pid")
	if runningInstance(path) != "" {
		t.Fatal("no file: no running studio")
	}
	b, _ := json.Marshal(instanceFile{PID: otherPID, URL: srv.URL})
	_ = os.WriteFile(path, b, 0o644)
	if got := runningInstance(path); got != srv.URL {
		t.Fatalf("running studio not found: %q", got)
	}
	// A stale file: another program (or another studio) answers on the port.
	b, _ = json.Marshal(instanceFile{PID: 12345, URL: srv.URL})
	_ = os.WriteFile(path, b, 0o644)
	if runningInstance(path) != "" {
		t.Fatal("a different pid must not count as this studio")
	}
	// Nothing listens any more.
	b, _ = json.Marshal(instanceFile{PID: otherPID, URL: "http://127.0.0.1:1"})
	_ = os.WriteFile(path, b, 0o644)
	if runningInstance(path) != "" {
		t.Fatal("a studio that does not answer is not running")
	}
}

func TestInstanceFileOwnership(t *testing.T) {
	path := filepath.Join(t.TempDir(), "kleos.pid")
	writeInstance(path, "http://127.0.0.1:7654")
	if runningInstance(path) != "" {
		t.Fatal("our own file must not count as another studio")
	}
	// After an update the new process owns the file: the old one keeps it.
	b, _ := json.Marshal(instanceFile{PID: os.Getpid() + 1, URL: "http://127.0.0.1:7654"})
	_ = os.WriteFile(path, b, 0o644)
	removeInstance(path)
	if _, err := os.Stat(path); err != nil {
		t.Fatal("the file of the new process must stay")
	}
	writeInstance(path, "http://127.0.0.1:7654")
	removeInstance(path)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("our own file must be removed")
	}
}
