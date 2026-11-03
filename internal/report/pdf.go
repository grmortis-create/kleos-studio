package report

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"
)

// ErrNoBrowser means that this computer has no browser that can print a PDF.
var ErrNoBrowser = errors.New("no Edge or Chrome on this computer")

// findBrowser returns a Chromium browser of this computer.
func findBrowser() string {
	var paths []string
	switch runtime.GOOS {
	case "windows":
		for _, root := range []string{os.Getenv("ProgramFiles(x86)"), os.Getenv("ProgramFiles"), os.Getenv("LocalAppData")} {
			if root == "" {
				continue
			}
			paths = append(paths, filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe"),
				filepath.Join(root, "Google", "Chrome", "Application", "chrome.exe"))
		}
	case "darwin":
		paths = []string{"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge"}
	}
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	for _, name := range []string{"google-chrome", "chromium", "chromium-browser", "microsoft-edge", "msedge", "chrome"} {
		if p, err := exec.LookPath(name); err == nil {
			return p
		}
	}
	return ""
}

// HTMLToPDF prints a report page to a PDF with the browser of this computer.
// The browser runs with its own empty profile, so it does not touch the
// user's open browser, and it stops when the file is ready.
func HTMLToPDF(ctx context.Context, html []byte) ([]byte, error) {
	browser := findBrowser()
	if browser == "" {
		return nil, ErrNoBrowser
	}
	dir, err := os.MkdirTemp("", "kleos-pdf-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	page := filepath.Join(dir, "report.html")
	if err := os.WriteFile(page, html, 0o600); err != nil {
		return nil, err
	}
	out := filepath.Join(dir, "report.pdf")
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, browser,
		"--headless=new",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-extensions",
		"--no-pdf-header-footer",
		"--virtual-time-budget=8000", // time for the thumbnails to load
		"--user-data-dir="+filepath.Join(dir, "profile"),
		"--print-to-pdf="+out,
		(&url.URL{Scheme: "file", Path: "/" + filepath.ToSlash(page)}).String(),
	)
	prepareBrowser(cmd)
	cmd.WaitDelay = 5 * time.Second
	output, runErr := cmd.CombinedOutput()
	b, err := os.ReadFile(out)
	if err != nil || len(b) < 5 || string(b[:5]) != "%PDF-" {
		if runErr != nil {
			return nil, fmt.Errorf("print the PDF: %w", runErr)
		}
		return nil, fmt.Errorf("print the PDF: the browser made no file (%s)", trimOutput(output))
	}
	return b, nil
}

func trimOutput(b []byte) string {
	const maxLen = 200
	if len(b) > maxLen {
		b = b[len(b)-maxLen:]
	}
	return string(b)
}
