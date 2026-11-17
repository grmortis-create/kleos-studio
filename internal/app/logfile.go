package app

import (
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
)

// The log of the studio also goes to a file in the data folder: data/logs/
// viewforge.log. A crash report goes there too. So when the studio stops, the
// reason stays on the disk, also after its window is closed.

const logMaxBytes = 5 << 20 // a bigger file moves to viewforge.old.log at start

// teeWriter writes to every writer and ignores the errors of one: a closed
// console must not stop the file log.
type teeWriter struct {
	mu sync.Mutex
	ws []io.Writer
}

func (t *teeWriter) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, w := range t.ws {
		_, _ = w.Write(p)
	}
	return len(p), nil
}

// openLogFile starts the file log. It returns a close function.
func openLogFile(dataDir string) func() {
	dir := filepath.Join(dataDir, "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		log.Printf("log file: %v", err)
		return func() {}
	}
	path := filepath.Join(dir, "viewforge.log")
	if st, err := os.Stat(path); err == nil && st.Size() > logMaxBytes {
		_ = os.Rename(path, filepath.Join(dir, "viewforge.old.log"))
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		log.Printf("log file: %v", err)
		return func() {}
	}
	log.SetOutput(&teeWriter{ws: []io.Writer{os.Stderr, f}})
	log.SetFlags(log.Ldate | log.Ltime)
	// A crash (a panic or a fatal error) writes its report to the file too.
	if err := debug.SetCrashOutput(f, debug.CrashOptions{}); err != nil {
		log.Printf("crash log: %v", err)
	}
	log.Printf("ViewForge starts (pid %d)", os.Getpid())
	return func() {
		log.Printf("ViewForge stopped (pid %d)", os.Getpid())
		log.SetOutput(os.Stderr)
		// The crash output keeps its own copy of the file: release it too.
		_ = debug.SetCrashOutput(nil, debug.CrashOptions{})
		_ = f.Close()
	}
}
