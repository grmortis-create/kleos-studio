package clipengine

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Pinned tool versions (checked with their published SHA-256 files).
const (
	uvVersion   = "0.13.6"
	denoVersion = "v2.9.8"
	// BtbN builds are rebuilt daily under the "latest" tag; the checksum file
	// of the same release is used.
	ffmpegAsset = "ffmpeg-n8.1-latest-win64-gpl-8.1.zip"
	ffmpegBase  = "https://github.com/BtbN/FFmpeg-Builds/releases/download/latest/"
)

func triple() (string, bool) {
	switch runtime.GOOS + "/" + runtime.GOARCH {
	case "windows/amd64":
		return "x86_64-pc-windows-msvc", true
	case "darwin/arm64":
		return "aarch64-apple-darwin", true
	case "darwin/amd64":
		return "x86_64-apple-darwin", true
	case "linux/amd64":
		return "x86_64-unknown-linux-gnu", true
	case "linux/arm64":
		return "aarch64-unknown-linux-gnu", true
	}
	return "", false
}

func uvAsset() (string, bool) {
	t, ok := triple()
	if !ok {
		return "", false
	}
	if runtime.GOOS == "windows" {
		return "uv-" + t + ".zip", true
	}
	return "uv-" + t + ".tar.gz", true
}

// InstallOptions are chosen in the install dialog.
type InstallOptions struct {
	GPU bool `json:"gpu"` // install the NVIDIA CUDA libraries for fast speech recognition
}

// Install downloads and sets up everything the engine needs. It can run again
// to repair an install. report gets 0-1 progress and a message.
func (m *Manager) Install(ctx context.Context, opts InstallOptions, report func(p float64, msg string)) (err error) {
	if report == nil {
		report = func(float64, string) {}
	}
	if !Supported() {
		return fmt.Errorf("the built-in clip engine does not run on %s/%s", runtime.GOOS, runtime.GOARCH)
	}
	m.mu.Lock()
	if m.phase == "installing" || m.booting != nil {
		m.mu.Unlock()
		return errors.New("the clip engine is busy - wait until it is ready")
	}
	m.mu.Unlock()
	m.Stop()
	m.mu.Lock()
	m.phase, m.lastErr = "installing", ""
	m.mu.Unlock()
	step := func(p float64, msg string) {
		m.setPhase("installing", msg, p)
		report(p, msg)
	}
	defer func() {
		m.mu.Lock()
		if err != nil {
			m.phase, m.lastErr, m.message = "error", err.Error(), ""
		} else {
			m.phase, m.message, m.progress = "stopped", "", 0
		}
		m.diskAt = time.Time{}
		m.mu.Unlock()
	}()

	logw := m.openLog("install.log")
	defer logw.Close()
	m.mu.Lock()
	m.st.Complete = false
	m.st.UseGPU = opts.GPU
	m.mu.Unlock()

	step(0.01, "Writing the engine files")
	if err := m.syncSource(); err != nil {
		return err
	}
	if err := m.installUV(ctx, func(p float64) { step(0.02+0.05*p, "Downloading uv (the Python installer)") }); err != nil {
		return err
	}
	step(0.08, "Installing Python "+pythonVersion)
	if err := m.installPython(ctx, logw); err != nil {
		return err
	}
	if err := m.installPackages(ctx, logw, func(p float64, msg string) { step(0.15+0.5*p, msg) }); err != nil {
		return err
	}
	if opts.GPU {
		step(0.66, "Installing the NVIDIA libraries for the GPU (about 1 GB)")
		if err := runLogged(ctx, logw, m.uvEnv(), m.dir, lineReporter(func(l string) { step(0.66, "GPU libraries: "+l) }),
			m.uvPath(), "pip", "install", "--python", m.venvPython(), "nvidia-cublas-cu12==12.*", "nvidia-cudnn-cu12==9.*"); err != nil {
			return err
		}
	}
	if err := m.installFFmpeg(ctx, func(p float64, msg string) { step(0.72+0.1*p, msg) }); err != nil {
		return err
	}
	if err := m.installJS(ctx, func(p float64, msg string) { step(0.83+0.05*p, msg) }); err != nil {
		return err
	}
	modelName := "small"
	if opts.GPU {
		modelName = "large-v3-turbo"
	}
	step(0.89, "Downloading the speech model ("+modelName+")")
	script := "import sys\nfrom faster_whisper.utils import download_model\ndownload_model(sys.argv[1])\n"
	if err := runLogged(ctx, logw, m.env(""), m.dir, lineReporter(func(l string) { step(0.9, "Speech model: "+l) }),
		m.venvPython(), "-c", script, modelName); err != nil {
		// Not fatal: the engine downloads the model on the first clip job.
		fmt.Fprintf(logw, "speech model download skipped: %v\n", err)
	}
	m.mu.Lock()
	m.st.Complete = true
	m.st.InstalledAt = time.Now().UTC()
	m.st.Version = m.Version()
	m.st.LockHash = m.lockHash()
	err = m.saveState()
	m.mu.Unlock()
	_ = os.RemoveAll(m.path("downloads"))
	step(1, "The clip engine is installed")
	return err
}

// lineReporter shortens uv/pip output lines for the progress message.
func lineReporter(fn func(string)) func(string) {
	last := time.Time{}
	return func(l string) {
		if time.Since(last) < 400*time.Millisecond {
			return
		}
		last = time.Now()
		if len(l) > 90 {
			l = l[:90] + "…"
		}
		fn(l)
	}
}

func (m *Manager) uvPath() string { return m.path("uv", exe("uv")) }

func (m *Manager) uvEnv() []string {
	env := m.env("")
	return append(env,
		"UV_PYTHON_INSTALL_DIR="+m.path("python"),
		"UV_PYTHON_PREFERENCE=only-managed",
		"UV_NO_CONFIG=1",
		"UV_NO_CACHE=1",
		"UV_LINK_MODE=copy",
		"UV_NO_PROGRESS=1",
	)
}

func (m *Manager) installUV(ctx context.Context, progress func(float64)) error {
	if fileExists(m.uvPath()) {
		return nil
	}
	asset, _ := uvAsset()
	base := "https://github.com/astral-sh/uv/releases/download/" + uvVersion + "/"
	sum, err := fetchChecksum(ctx, m.hc, base+asset+".sha256", asset)
	if err != nil {
		return err
	}
	dl := m.path("downloads", asset)
	if err := download(ctx, m.hc, base+asset, dl, sum, func(d, t int64) {
		if t > 0 {
			progress(float64(d) / float64(t))
		}
	}); err != nil {
		return err
	}
	return extractFiles(dl, m.path("uv"), exe("uv"))
}

func (m *Manager) installPython(ctx context.Context, logw io.Writer) error {
	env := m.uvEnv()
	if err := runLogged(ctx, logw, env, m.dir, nil, m.uvPath(), "python", "install", pythonVersion); err != nil {
		return err
	}
	if fileExists(m.venvPython()) {
		out, err := exec.CommandContext(ctx, m.venvPython(), "-c", "import sys;print('%d.%d'%sys.version_info[:2])").Output()
		if err == nil && strings.TrimSpace(string(out)) == pythonVersion {
			return nil
		}
	}
	_ = os.RemoveAll(m.path("venv"))
	return runLogged(ctx, logw, env, m.dir, nil, m.uvPath(), "venv", "--python", pythonVersion, m.path("venv"))
}

// installPackages installs requirements.lock into the venv.
func (m *Manager) installPackages(ctx context.Context, logw io.Writer, report func(p float64, msg string)) error {
	lock := filepath.Join(m.srcDir(), "requirements.lock")
	if !fileExists(lock) {
		return errors.New("requirements.lock is missing from the engine source")
	}
	report(0, "Installing the Python packages (about 1 GB, a few minutes)")
	n := 0
	return runLogged(ctx, logw, m.uvEnv(), m.dir, lineReporter(func(l string) {
		n++
		p := float64(n) / 120
		if p > 0.95 {
			p = 0.95
		}
		report(p, "Python packages: "+l)
	}), m.uvPath(), "pip", "install", "--python", m.venvPython(), "-r", lock)
}

func (m *Manager) installFFmpeg(ctx context.Context, report func(p float64, msg string)) error {
	setState := func(dir, kind string) {
		m.mu.Lock()
		m.st.FFmpegDir, m.st.FFmpeg = dir, kind
		m.mu.Unlock()
	}
	dir := m.path("tools", "ffmpeg")
	if fileExists(filepath.Join(dir, exe("ffmpeg"))) && fileExists(filepath.Join(dir, exe("ffprobe"))) {
		setState(dir, "bundled")
		return nil
	}
	if runtime.GOOS != "windows" {
		if _, err := exec.LookPath("ffmpeg"); err == nil {
			if _, err := exec.LookPath("ffprobe"); err == nil {
				setState("", "system")
				return nil
			}
		}
		return errors.New("ffmpeg is missing: install it first (macOS: brew install ffmpeg, Linux: sudo apt install ffmpeg), then install the clip engine again")
	}
	report(0, "Downloading ffmpeg (about 150 MB)")
	sum, err := fetchChecksum(ctx, m.hc, ffmpegBase+"checksums.sha256", ffmpegAsset)
	if err != nil {
		return err
	}
	dl := m.path("downloads", ffmpegAsset)
	if err := download(ctx, m.hc, ffmpegBase+ffmpegAsset, dl, sum, func(d, t int64) {
		if t > 0 {
			report(float64(d)/float64(t), fmt.Sprintf("Downloading ffmpeg (%d of %d MB)", d>>20, t>>20))
		}
	}); err != nil {
		return err
	}
	report(1, "Unpacking ffmpeg")
	if err := extractFiles(dl, dir, "ffmpeg.exe", "ffprobe.exe"); err != nil {
		return err
	}
	_ = os.Remove(dl)
	setState(dir, "bundled")
	return nil
}

// installJS makes a JavaScript runtime available to yt-dlp (YouTube needs one).
func (m *Manager) installJS(ctx context.Context, report func(p float64, msg string)) error {
	setState := func(dir, kind string) {
		m.mu.Lock()
		m.st.JSDir, m.st.JSRuntime = dir, kind
		m.mu.Unlock()
	}
	dir := m.path("tools", "deno")
	if fileExists(filepath.Join(dir, exe("deno"))) {
		setState(dir, "deno")
		return nil
	}
	if _, err := exec.LookPath("deno"); err == nil {
		setState("", "deno")
		return nil
	}
	if _, err := exec.LookPath("node"); err == nil {
		setState("", "node")
		return nil
	}
	t, _ := triple()
	asset := "deno-" + t + ".zip"
	base := "https://github.com/denoland/deno/releases/download/" + denoVersion + "/"
	report(0, "Downloading deno (JavaScript runtime for YouTube downloads)")
	sum, err := fetchChecksum(ctx, m.hc, base+asset+".sha256sum", asset)
	if err != nil {
		return err
	}
	dl := m.path("downloads", asset)
	if err := download(ctx, m.hc, base+asset, dl, sum, func(d, t int64) {
		if t > 0 {
			report(float64(d)/float64(t), fmt.Sprintf("Downloading deno (%d of %d MB)", d>>20, t>>20))
		}
	}); err != nil {
		return err
	}
	if err := extractFiles(dl, dir, exe("deno")); err != nil {
		return err
	}
	_ = os.Remove(dl)
	setState(dir, "deno")
	return nil
}
