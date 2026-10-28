package clipengine

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func TestParseChecksum(t *testing.T) {
	h := strings.Repeat("ab", 32)
	other := strings.Repeat("cd", 32)
	cases := []struct{ text, name, want string }{
		{h + "\n", "uv.zip", h}, // bare hash
		{h + " *uv-x86_64-pc-windows-msvc.zip\n", "uv-x86_64-pc-windows-msvc.zip", h}, // uv style
		{other + "  a.zip\n" + h + "  ffmpeg-n8.1-latest-win64-gpl-8.1.zip\n", "ffmpeg-n8.1-latest-win64-gpl-8.1.zip", h},
		{"SHA256 hash of deno.zip:\r\n" + strings.ToUpper(h) + "\r\n", "deno.zip", h}, // PowerShell style
	}
	for _, c := range cases {
		got, err := parseChecksum(c.text, c.name)
		if err != nil || got != c.want {
			t.Errorf("parseChecksum(%q) = %q, %v", c.text, got, err)
		}
	}
	if _, err := parseChecksum(other+"  a.zip\n"+h+"  b.zip\n", "c.zip"); err == nil {
		t.Error("expected an error for a name that is not in the list")
	}
}

func TestExtractFilesFlatAndSafe(t *testing.T) {
	dir := t.TempDir()
	archive := filepath.Join(dir, "tools.zip")
	f, _ := os.Create(archive)
	zw := zip.NewWriter(f)
	for name, body := range map[string]string{
		"ffmpeg-n8.1/bin/ffmpeg.exe":  "ff",
		"ffmpeg-n8.1/bin/ffprobe.exe": "fp",
		"../../evil/ffplay.exe":       "x",
		"ffmpeg-n8.1/doc/readme.txt":  "doc",
	} {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	_ = f.Close()
	out := filepath.Join(dir, "out")
	if err := extractFiles(archive, out, "ffmpeg.exe", "ffprobe.exe"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(filepath.Join(out, "ffprobe.exe")); string(b) != "fp" {
		t.Fatalf("ffprobe content %q", b)
	}
	entries, _ := os.ReadDir(out)
	if len(entries) != 2 {
		t.Fatalf("only the two wanted files may be written, got %d", len(entries))
	}
	if err := extractFiles(archive, out, "missing.exe"); err == nil {
		t.Fatal("expected an error for a missing file")
	}
}

func testSource(version string) fstest.MapFS {
	return fstest.MapFS{
		"VERSION":                     {Data: []byte(version + "\n")},
		"requirements.lock":           {Data: []byte("fastapi==1.0\n")},
		"app/__init__.py":             {Data: []byte("")},
		"app/main.py":                 {Data: []byte("print('engine')\n")},
		"app/__pycache__/main.pyc":    {Data: []byte("junk")},
		"app/vendor/assets/model.txt": {Data: []byte("model")},
	}
}

func TestSyncSourceWritesAndReplaces(t *testing.T) {
	dir := t.TempDir()
	m := New(dir, testSource("1.0.0"), nil)
	if m.Version() != "1.0.0" {
		t.Fatalf("version %q", m.Version())
	}
	if err := m.syncSource(); err != nil {
		t.Fatal(err)
	}
	src1 := m.srcDir()
	if !strings.HasPrefix(filepath.Base(src1), "src-") || !fileExists(filepath.Join(src1, "app", "main.py")) || !fileExists(filepath.Join(src1, "requirements.lock")) {
		t.Fatal("source not written")
	}
	if fileExists(filepath.Join(src1, "app", "__pycache__")) {
		t.Fatal("__pycache__ must not be written")
	}
	first := m.st.SrcHash

	// A new program version brings new engine files.
	src2 := testSource("1.0.1")
	src2["app/main.py"] = &fstest.MapFile{Data: []byte("print('engine 2')\n")}
	delete(src2, "app/vendor/assets/model.txt")
	m.src = src2
	if err := m.syncSource(); err != nil {
		t.Fatal(err)
	}
	if m.st.SrcHash == first {
		t.Fatal("hash did not change")
	}
	src2dir := m.srcDir()
	if src2dir == src1 {
		t.Fatal("a new version must get a new folder")
	}
	if b, _ := os.ReadFile(filepath.Join(src2dir, "app", "main.py")); !strings.Contains(string(b), "engine 2") {
		t.Fatal("source not replaced")
	}
	if fileExists(filepath.Join(src2dir, "app", "vendor", "assets", "model.txt")) {
		t.Fatal("removed files must disappear")
	}
	if fileExists(src1) || fileExists(src2dir+".new") {
		t.Fatal("old or temporary folders left behind")
	}
}

func TestStartNeedsInstall(t *testing.T) {
	m := New(t.TempDir(), testSource("1.0.0"), nil)
	if m.Installed() {
		t.Fatal("a new folder is not installed")
	}
	if err := m.Start(context.Background()); !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("Start = %v", err)
	}
	if _, err := m.EnsureRunning(context.Background()); !errors.Is(err, ErrNotInstalled) {
		t.Fatalf("EnsureRunning = %v", err)
	}
	st := m.Status()
	if st.Installed || st.Running || st.Version != "1.0.0" {
		t.Fatalf("status %+v", st)
	}
}

func TestEnvAndToken(t *testing.T) {
	t.Setenv("YTA_GROQ_API_KEY", "should-not-leak")
	t.Setenv("PYTHONPATH", "C:/elsewhere")
	m := New(t.TempDir(), testSource("1.0.0"), nil)
	m.st.FFmpegDir = filepath.Join(m.dir, "tools", "ffmpeg")
	m.SetBridge("http://127.0.0.1:7654/api/internal/llm")
	env := strings.Join(m.env("tok123"), "\n")
	for _, want := range []string{"KCE_DATA_DIR=" + m.dataDir(), "HF_HOME=", "KCE_LLM_URL=http://127.0.0.1:7654/api/internal/llm", "KCE_LLM_TOKEN=tok123", "KCE_WHISPER_DEVICE=cpu"} {
		if !strings.Contains(env, want) {
			t.Errorf("env lacks %q", want)
		}
	}
	for _, bad := range []string{"should-not-leak", "C:/elsewhere"} {
		if strings.Contains(env, bad) {
			t.Errorf("env leaks %q", bad)
		}
	}
	if !strings.Contains(env, "PATH="+m.st.FFmpegDir) {
		t.Error("ffmpeg folder must come first on PATH")
	}
	if m.CheckToken("tok123") {
		t.Error("no engine runs, so no token is valid")
	}
	m.token = "tok123"
	if !m.CheckToken("tok123") || m.CheckToken("tok124") || m.CheckToken("") {
		t.Error("token check")
	}
}
