package app

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"
)

// One studio per data folder. A second start (a second double-click) opens
// the running studio in the browser and exits: two copies would run two
// schedulers on one database, and the old copy keeps its program file
// locked, which breaks the next update on Windows.

// Update retry delays (variables for tests).
var (
	updateRetryBusy   = 3 * time.Minute
	updateRetryFailed = 15 * time.Minute
)

// instanceFile is <data>/kleos.pid: the process and address of the studio
// that uses this data folder.
type instanceFile struct {
	PID int    `json:"pid"`
	URL string `json:"url"`
}

func writeInstance(path, url string) {
	b, _ := json.Marshal(instanceFile{PID: os.Getpid(), URL: url})
	_ = os.WriteFile(path, b, 0o644)
}

// removeInstance deletes the file only when it is still ours (after an
// update the new process has already written its own).
func removeInstance(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var f instanceFile
	if json.Unmarshal(b, &f) == nil && f.PID == os.Getpid() {
		_ = os.Remove(path)
	}
}

// runningInstance returns the address of another studio that uses this data
// folder and still answers, or "".
func runningInstance(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var f instanceFile
	if json.Unmarshal(b, &f) != nil || f.PID == 0 || f.PID == os.Getpid() || !strings.HasPrefix(f.URL, "http://") {
		return ""
	}
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(strings.TrimRight(f.URL, "/") + "/api/health")
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	var h struct {
		App string `json:"app"`
		PID int    `json:"pid"`
	}
	if json.NewDecoder(resp.Body).Decode(&h) != nil || h.App != "Kleos Studio" || h.PID != f.PID {
		return ""
	}
	return f.URL
}
