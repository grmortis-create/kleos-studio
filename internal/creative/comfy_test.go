package creative

import (
	"bufio"
	"context"
	"crypto/sha1"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image/color"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestParseHistory(t *testing.T) {
	tests := []struct {
		name      string
		body      string
		wantFound bool
		wantErr   string
		want      []comfyFile
	}{
		{name: "pending", body: `{}`},
		{
			name:      "images",
			body:      `{"p1":{"outputs":{"9":{"images":[{"filename":"kleos_00001_.png","subfolder":"kleos","type":"output"}]},"12":{"images":[{"filename":"prev.png","subfolder":"","type":"temp"}]}},"status":{"status_str":"success","completed":true,"messages":[]}}}`,
			wantFound: true,
			want:      []comfyFile{{Filename: "kleos_00001_.png", Subfolder: "kleos", Type: "output", Kind: "image", Node: "9"}},
		},
		{
			name:      "video outputs",
			body:      `{"p1":{"outputs":{"16":{"images":[{"filename":"MiniMax_00001_.mp4","subfolder":"video","type":"output"}],"animated":[true]},"20":{"gifs":[{"filename":"vhs_00001.webm","subfolder":"","type":"output","format":"video/webm"}]},"21":{"text":["hello"]}},"status":{"status_str":"success","completed":true}}}`,
			wantFound: true,
			want: []comfyFile{
				{Filename: "MiniMax_00001_.mp4", Subfolder: "video", Type: "output", Kind: "video", Node: "16"},
				{Filename: "vhs_00001.webm", Subfolder: "", Type: "output", Kind: "video", Node: "20"},
			},
		},
		{
			name:      "only previews",
			body:      `{"p1":{"outputs":{"5":{"images":[{"filename":"p.png","subfolder":"","type":"temp"}]}},"status":{"status_str":"success"}}}`,
			wantFound: true,
			want:      []comfyFile{{Filename: "p.png", Type: "temp", Kind: "image", Node: "5"}},
		},
		{
			name:      "execution error",
			body:      `{"p1":{"outputs":{},"status":{"status_str":"error","completed":false,"messages":[["execution_start",{"prompt_id":"p1"}],["execution_error",{"prompt_id":"p1","node_id":"4","node_type":"CheckpointLoaderSimple","exception_message":"Value not in list: ckpt_name 'x.safetensors'","exception_type":"ValueError"}]]}}}`,
			wantFound: true,
			wantErr:   "node 4 (CheckpointLoaderSimple) failed: Value not in list",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			files, found, err := parseHistory([]byte(tt.body), "p1")
			if found != tt.wantFound {
				t.Fatalf("found = %v", found)
			}
			if tt.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
					t.Fatalf("err = %v, want %q", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if fmt.Sprint(files) != fmt.Sprint(tt.want) {
				t.Errorf("files = %+v\nwant  %+v", files, tt.want)
			}
		})
	}
}

func TestParseComboOptions(t *testing.T) {
	old := json.RawMessage(`[["a.safetensors","b.ckpt"],{"tooltip":"x"}]`)
	newer := json.RawMessage(`["COMBO",{"options":["c.safetensors"]}]`)
	if got := parseComboOptions(old); fmt.Sprint(got) != "[a.safetensors b.ckpt]" {
		t.Errorf("old = %v", got)
	}
	if got := parseComboOptions(newer); fmt.Sprint(got) != "[c.safetensors]" {
		t.Errorf("new = %v", got)
	}
	if got := parseComboOptions(nil); got == nil || len(got) != 0 {
		t.Errorf("nil = %#v", got)
	}
}

func TestPromptError(t *testing.T) {
	body := `{"error":{"type":"prompt_outputs_failed_validation","message":"Prompt outputs failed validation","details":""},"node_errors":{"4":{"errors":[{"type":"value_not_in_list","message":"Value not in list","details":"ckpt_name: 'nope' not in []"}],"class_type":"CheckpointLoaderSimple"}}}`
	err := promptError(body)
	if !strings.Contains(err.Error(), "failed validation") || !strings.Contains(err.Error(), "node 4 (CheckpointLoaderSimple): Value not in list ckpt_name") {
		t.Errorf("err = %v", err)
	}
}

// fakeComfy is a minimal ComfyUI server: upload, prompt, history, view, ws.
type fakeComfy struct {
	t          *testing.T
	ws         bool
	mu         sync.Mutex
	prompt     map[string]any
	clientID   string
	uploaded   [][]byte
	historyHit atomic.Int32
	output     []byte
	outName    string
	wsConns    chan net.Conn
}

func (f *fakeComfy) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/system_stats", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"system":{"os":"nt","comfyui_version":"0.9.2","python_version":"3.12"},"devices":[{"name":"cuda:0 NVIDIA GeForce RTX 4070","type":"cuda","vram_total":12884901888,"vram_free":6442450944}]}`)
	})
	mux.HandleFunc("/queue", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"queue_running":[[1,"other",{},{},[]]],"queue_pending":[]}`)
	})
	mux.HandleFunc("/object_info/CheckpointLoaderSimple", func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"CheckpointLoaderSimple":{"input":{"required":{"ckpt_name":[["juggernautXL.safetensors","sdxl_base.safetensors"],{}]}}}}`)
	})
	mux.HandleFunc("/upload/image", func(w http.ResponseWriter, r *http.Request) {
		file, hdr, err := r.FormFile("image")
		if err != nil {
			f.t.Errorf("upload: %v", err)
			return
		}
		b, _ := io.ReadAll(file)
		f.mu.Lock()
		f.uploaded = append(f.uploaded, b)
		f.mu.Unlock()
		if r.FormValue("type") != "input" {
			f.t.Errorf("upload type = %q", r.FormValue("type"))
		}
		_, _ = io.WriteString(w, `{"name":"`+hdr.Filename+`","subfolder":"","type":"input"}`)
	})
	mux.HandleFunc("/prompt", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Prompt   map[string]any `json:"prompt"`
			ClientID string         `json:"client_id"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			f.t.Errorf("prompt decode: %v", err)
		}
		f.mu.Lock()
		f.prompt, f.clientID = body.Prompt, body.ClientID
		f.mu.Unlock()
		_, _ = io.WriteString(w, `{"prompt_id":"p-123","number":7,"node_errors":{}}`)
		if f.ws {
			go f.sendEvents()
		}
	})
	mux.HandleFunc("/history/p-123", func(w http.ResponseWriter, r *http.Request) {
		// Not finished on the first poll.
		if f.historyHit.Add(1) == 1 && !f.ws {
			_, _ = io.WriteString(w, `{}`)
			return
		}
		_, _ = io.WriteString(w, `{"p-123":{"outputs":{"9":{"images":[{"filename":"`+f.outName+`","subfolder":"kleos","type":"output"}]}},"status":{"status_str":"success","completed":true,"messages":[]}}}`)
	})
	mux.HandleFunc("/view", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("filename") != f.outName || q.Get("subfolder") != "kleos" || q.Get("type") != "output" {
			f.t.Errorf("view query = %v", q)
		}
		_, _ = w.Write(f.output)
	})
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		if !f.ws {
			http.Error(w, "no ws", http.StatusNotFound)
			return
		}
		conn := acceptWS(f.t, w, r)
		if conn != nil {
			f.wsConns <- conn
		}
	})
	return mux
}

func (f *fakeComfy) sendEvents() {
	conn := <-f.wsConns
	defer conn.Close()
	msgs := []string{
		`{"type":"status","data":{"status":{"exec_info":{"queue_remaining":1}}}}`,
		`{"type":"executing","data":{"node":"3","prompt_id":"p-123"}}`,
		`{"type":"progress","data":{"value":5,"max":20,"prompt_id":"p-123","node":"3"}}`,
		`{"type":"progress","data":{"value":20,"max":20,"prompt_id":"p-123","node":"3"}}`,
		`{"type":"executing","data":{"node":null,"prompt_id":"p-123"}}`,
	}
	for i, m := range msgs {
		if i == 2 {
			_ = writeServerFrame(conn, wsOpBinary, true, []byte{0, 0, 0, 1, 0xff, 0xd8}) // preview frame
			_ = writeServerFrame(conn, wsOpPing, true, []byte("hi"))
		}
		if err := writeServerFrame(conn, wsOpText, true, []byte(m)); err != nil {
			return
		}
	}
	time.Sleep(200 * time.Millisecond)
}

// acceptWS performs the server side of the websocket handshake.
func acceptWS(t *testing.T, w http.ResponseWriter, r *http.Request) net.Conn {
	if !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		http.Error(w, "upgrade required", http.StatusBadRequest)
		return nil
	}
	sum := sha1.Sum([]byte(r.Header.Get("Sec-WebSocket-Key") + wsGUID))
	hj, ok := w.(http.Hijacker)
	if !ok {
		t.Error("no hijacker")
		return nil
	}
	conn, brw, err := hj.Hijack()
	if err != nil {
		t.Error(err)
		return nil
	}
	_, _ = brw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
		base64.StdEncoding.EncodeToString(sum[:]) + "\r\n\r\n")
	_ = brw.Flush()
	return conn
}

// writeServerFrame writes an unmasked server frame.
func writeServerFrame(conn net.Conn, op byte, fin bool, payload []byte) error {
	b0 := op
	if fin {
		b0 |= 0x80
	}
	hdr := []byte{b0}
	switch n := len(payload); {
	case n < 126:
		hdr = append(hdr, byte(n))
	case n <= 0xffff:
		hdr = append(hdr, 126, byte(n>>8), byte(n))
	default:
		hdr = append(hdr, 127)
		hdr = binary.BigEndian.AppendUint64(hdr, uint64(n))
	}
	_, err := conn.Write(append(hdr, payload...))
	return err
}

func TestRunWorkflow(t *testing.T) {
	for _, useWS := range []bool{false, true} {
		t.Run(fmt.Sprintf("ws=%v", useWS), func(t *testing.T) {
			out := pngBytes(t, 40, 24, color.RGBA{10, 200, 10, 255})
			fc := &fakeComfy{t: t, ws: useWS, output: out, outName: "thumb_00001_.png", wsConns: make(chan net.Conn, 1)}
			srv := httptest.NewServer(fc.handler())
			defer srv.Close()
			svc, _ := newTestService(t, Config{ComfyURL: srv.URL}, nil)
			ref := pngBytes(t, 16, 16, color.White)
			var msgs []string
			var mu sync.Mutex
			outs, err := svc.RunWorkflow(context.Background(), WorkflowImg2Img, map[string]any{
				"prompt": "cozy kitchen",
				"image":  ref,
				"seed":   "77",
				"steps":  12,
			}, func(p float64, msg string) {
				mu.Lock()
				msgs = append(msgs, msg)
				mu.Unlock()
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(outs) != 1 || outs[0].Kind != "image" || !strings.HasSuffix(outs[0].File, ".png") || outs[0].URL != "/media/"+outs[0].File {
				t.Fatalf("outs = %+v", outs)
			}
			saved, err := os.ReadFile(filepath.Join(svc.conf().MediaDir, filepath.FromSlash(outs[0].File)))
			if err != nil || string(saved) != string(out) {
				t.Errorf("saved output mismatch: %v", err)
			}
			fc.mu.Lock()
			defer fc.mu.Unlock()
			if len(fc.uploaded) != 1 || string(fc.uploaded[0]) != string(ref) {
				t.Errorf("uploaded = %d files", len(fc.uploaded))
			}
			ks := fc.prompt["3"].(map[string]any)["inputs"].(map[string]any)
			if ks["seed"] != float64(77) || ks["steps"] != float64(12) || ks["denoise"] != 0.6 || ks["cfg"] != float64(6) {
				t.Errorf("KSampler inputs = %v", ks)
			}
			ck := fc.prompt["4"].(map[string]any)["inputs"].(map[string]any)
			if ck["ckpt_name"] != "juggernautXL.safetensors" {
				t.Errorf("auto ckpt = %v", ck["ckpt_name"])
			}
			li := fc.prompt["10"].(map[string]any)["inputs"].(map[string]any)
			if s, _ := li["image"].(string); !strings.HasPrefix(s, "kleos_") {
				t.Errorf("LoadImage.image = %v", li["image"])
			}
			if fc.clientID == "" {
				t.Error("client_id missing")
			}
			if useWS {
				mu.Lock()
				joined := strings.Join(msgs, "|")
				mu.Unlock()
				if !strings.Contains(joined, "KSampler step 5/20") {
					t.Errorf("progress messages = %s", joined)
				}
			}
		})
	}
}

func TestGenerateImagesComfy(t *testing.T) {
	fc := &fakeComfy{t: t, output: pngBytes(t, 40, 24, color.Black), outName: "t.png", wsConns: make(chan net.Conn, 1)}
	srv := httptest.NewServer(fc.handler())
	defer srv.Close()
	svc, log := newTestService(t, Config{ComfyURL: srv.URL}, nil)
	imgs, err := svc.GenerateImages(context.Background(), ImageRequest{Provider: ProviderComfy, Prompt: "castle", Model: "sdxl_base.safetensors", Seed: 5}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(imgs) != 1 || imgs[0].Provider != ProviderComfy || imgs[0].Model != "sdxl_base.safetensors" {
		t.Fatalf("imgs = %+v", imgs)
	}
	checkSaved(t, svc.conf().MediaDir, imgs[0])
	fc.mu.Lock()
	ks := fc.prompt["3"].(map[string]any)["inputs"].(map[string]any)
	lat := fc.prompt["5"].(map[string]any)["inputs"].(map[string]any)
	fc.mu.Unlock()
	if ks["seed"] != float64(5) || lat["width"] != float64(1344) || lat["height"] != float64(768) {
		t.Errorf("seed=%v size=%vx%v", ks["seed"], lat["width"], lat["height"])
	}
	if evs := log.all(); len(evs) != 1 || !evs[0].OK || evs[0].Provider != ProviderComfy {
		t.Errorf("usage = %+v", evs)
	}
}

func TestComfyStatus(t *testing.T) {
	fc := &fakeComfy{t: t, wsConns: make(chan net.Conn, 1)}
	srv := httptest.NewServer(fc.handler())
	defer srv.Close()
	svc, _ := newTestService(t, Config{ComfyURL: srv.URL}, nil)
	st := svc.ComfyStatus(context.Background())
	if !st.Online || st.Version != "0.9.2" || st.VRAMTotalMB != 12288 || st.VRAMFreeMB != 6144 || st.QueueRunning != 1 || len(st.Checkpoints) != 2 {
		t.Errorf("status = %+v", st)
	}

	// Offline: a closed port answers fast with Online=false.
	l, _ := net.Listen("tcp", "127.0.0.1:0")
	addr := l.Addr().String()
	l.Close()
	off, _ := newTestService(t, Config{ComfyURL: "http://" + addr}, nil)
	start := time.Now()
	st = off.ComfyStatus(context.Background())
	if st.Online || st.Error == "" || time.Since(start) > 3*time.Second {
		t.Errorf("offline status = %+v in %v", st, time.Since(start))
	}
	_, err := off.RunWorkflow(context.Background(), WorkflowTxt2Img, map[string]any{"prompt": "x"}, nil)
	if !errors.Is(err, ErrOffline) {
		t.Errorf("offline run err = %v", err)
	}
}

func TestWSClientFragmentsAndPing(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		conn := acceptWS(t, w, r)
		if conn == nil {
			return
		}
		defer conn.Close()
		_ = writeServerFrame(conn, wsOpText, false, []byte(`{"type":`))
		_ = writeServerFrame(conn, wsOpPing, true, []byte("p"))
		_ = writeServerFrame(conn, wsOpCont, true, []byte(`"x"}`))
		// Expect a masked pong back.
		br := bufio.NewReader(conn)
		var hdr [2]byte
		if _, err := io.ReadFull(br, hdr[:]); err != nil {
			t.Error(err)
			return
		}
		if hdr[0]&0x0f != wsOpPong || hdr[1]&0x80 == 0 {
			t.Errorf("pong header = %x", hdr)
		}
		big := strings.Repeat("a", 70000)
		_ = writeServerFrame(conn, wsOpText, true, []byte(big))
		_ = writeServerFrame(conn, wsOpClose, true, []byte{0x03, 0xe8})
		time.Sleep(100 * time.Millisecond)
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := dialWS(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws?clientId=abc")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	op, msg, err := c.ReadMessage()
	if err != nil || op != wsOpText || string(msg) != `{"type":"x"}` {
		t.Fatalf("msg = %q op=%d err=%v", msg, op, err)
	}
	_, msg, err = c.ReadMessage()
	if err != nil || len(msg) != 70000 {
		t.Fatalf("big message len=%d err=%v", len(msg), err)
	}
	if _, _, err := c.ReadMessage(); !errors.Is(err, io.EOF) {
		t.Errorf("close err = %v", err)
	}
}
