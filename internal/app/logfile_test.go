package app

import (
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return 0, errors.New("closed console") }

// A closed console must not stop the file log.
func TestTeeWriterIgnoresABrokenWriter(t *testing.T) {
	var a, b strings.Builder
	tw := &teeWriter{ws: []io.Writer{&a, brokenWriter{}, &b}}
	if n, err := tw.Write([]byte("x")); n != 1 || err != nil || a.String() != "x" || b.String() != "x" {
		t.Fatalf("n %d err %v a %q b %q", n, err, a.String(), b.String())
	}
}

func TestOpenLogFile(t *testing.T) {
	dir := t.TempDir()
	closeLog := openLogFile(dir)
	log.Printf("hello from the test")
	closeLog()
	data, err := os.ReadFile(filepath.Join(dir, "logs", "viewforge.log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ViewForge starts", "hello from the test", "ViewForge stopped"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("the log has no %q", want)
		}
	}
}
