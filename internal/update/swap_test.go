package update

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(s), 0o755); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestSwap(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "kleos.exe")
	write(t, exe, "v1")
	write(t, exe+".new", "v2")
	if err := swap(context.Background(), exe, exe+".new"); err != nil {
		t.Fatal(err)
	}
	if read(t, exe) != "v2" || read(t, exe+".old") != "v1" {
		t.Fatal("the new program must replace the old one")
	}
}

// The case of the co-developer: an old copy still runs from exe.old, so
// Windows locks that file. The update must still work.
func TestSwapWithLockedOld(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows locks a file that is open")
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "kleos.exe")
	write(t, exe, "v2")
	write(t, exe+".old", "v1 still running")
	lock, err := os.Open(exe + ".old") // Go opens without FILE_SHARE_DELETE
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	write(t, exe+".new", "v3")
	if err := swap(context.Background(), exe, exe+".new"); err != nil {
		t.Fatalf("swap with a locked exe.old: %v", err)
	}
	if read(t, exe) != "v3" {
		t.Fatal("the new program is not in place")
	}
	entries, _ := os.ReadDir(dir)
	moved := false
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "kleos.exe.old-") && read(t, filepath.Join(dir, e.Name())) == "v2" {
			moved = true
		}
	}
	if !moved {
		t.Fatalf("the running program must move to a free .old-<time> name: %v", entries)
	}

	// Cleanup removes the free files and keeps the locked one.
	cleanupOld(exe)
	entries, _ = os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "kleos.exe.old-") {
			t.Fatalf("%s was not removed", e.Name())
		}
	}
	if _, err := os.Stat(exe + ".old"); err != nil {
		t.Fatal("the locked file cannot be removed yet and must stay")
	}
	lock.Close()
	cleanupOld(exe)
	if _, err := os.Stat(exe + ".old"); !os.IsNotExist(err) {
		t.Fatal("after the old copy stops, cleanup removes exe.old")
	}
}

func TestSwapFailsWithClearMessage(t *testing.T) {
	oldTries, oldWait := renameTries, renameWait
	renameTries, renameWait = 2, 10*time.Millisecond
	t.Cleanup(func() { renameTries, renameWait = oldTries, oldWait })
	dir := t.TempDir()
	exe := filepath.Join(dir, "missing.exe") // nothing to rename
	write(t, exe+".new", "v2")
	err := swap(context.Background(), exe, exe+".new")
	if err == nil || !strings.Contains(err.Error(), "Close every other copy of Kleos Studio") {
		t.Fatalf("err = %v", err)
	}
}
