package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"cad-file-organizer/internal/organizer"
)

//go:embed web/*
var webFS embed.FS

func main() {
	noBrowser := flag.Bool("no-browser", false, "Do not auto-open the app window")
	addrFlag := flag.String("addr", "127.0.0.1:0", "Bind address (default ephemeral localhost port)")
	flag.Parse()

	mux := http.NewServeMux()
	var mu sync.Mutex
	var closingTimer *time.Timer
	var heartbeatTimer *time.Timer
	var activeReqs atomic.Int64
	var shuttingDown atomic.Bool
	autoShutdown := !*noBrowser

	exitProcess := func() {
		if shuttingDown.CompareAndSwap(false, true) {
			os.Exit(0)
		}
	}

	var scheduleClosing func(delay time.Duration)
	scheduleClosing = func(delay time.Duration) {
		if !autoShutdown {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		if closingTimer != nil {
			closingTimer.Stop()
		}
		closingTimer = time.AfterFunc(delay, func() {
			if activeReqs.Load() > 0 {
				scheduleClosing(1 * time.Second)
				return
			}
			exitProcess()
		})
	}

	var resetHeartbeat func(hidden bool)
	resetHeartbeat = func(hidden bool) {
		mu.Lock()
		defer mu.Unlock()
		if !hidden && closingTimer != nil {
			closingTimer.Stop()
			closingTimer = nil
		}
		if !autoShutdown {
			return
		}
		if heartbeatTimer != nil {
			heartbeatTimer.Stop()
			heartbeatTimer = nil
		}
		if hidden {
			// Avoid exiting when the window is merely minimized and browser timers are throttled.
			return
		}
		heartbeatTimer = time.AfterFunc(30*time.Second, func() {
			if activeReqs.Load() > 0 {
				resetHeartbeat(false)
				return
			}
			exitProcess()
		})
	}

	resetShutdown := func() {
		resetHeartbeat(false)
	}

	writeJSON := func(w http.ResponseWriter, status int, v any) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(v)
	}

	mux.HandleFunc("/api/config", func(w http.ResponseWriter, r *http.Request) {
		resetShutdown()
		switch r.Method {
		case http.MethodGet:
			writeJSON(w, http.StatusOK, organizer.LoadConfig())
		case http.MethodPost, http.MethodPut:
			var cfg organizer.Config
			if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
				return
			}
			if err := organizer.SaveConfig(cfg); err != nil {
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "config": cfg})
		default:
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
		}
	})

	mux.HandleFunc("/api/config/reset", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
			return
		}
		def := organizer.DefaultConfig()
		_ = organizer.SaveConfig(def)
		writeJSON(w, http.StatusOK, def)
	})

	mux.HandleFunc("/api/browse", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
			return
		}
		var body struct {
			Title string `json:"title"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body.Title == "" {
			body.Title = "정리할 폴더를 선택하세요"
		}
		selected, err := organizer.BrowseFolder(body.Title)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"path": selected})
	})

	mux.HandleFunc("/api/scan", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
			return
		}
		var cfg organizer.Config
		if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "요청 데이터 파싱 실패: " + err.Error()})
			return
		}
		_ = organizer.SaveConfig(cfg)
		res, err := organizer.Scan(cfg)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("/api/execute", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
			return
		}
		var req organizer.ExecuteRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "요청 데이터 파싱 실패: " + err.Error()})
			return
		}
		manifest, err := organizer.Execute(req)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"error": err.Error(), "manifest": manifest})
			return
		}
		writeJSON(w, http.StatusOK, manifest)
	})

	mux.HandleFunc("/api/history", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
			return
		}
		list, err := organizer.ListHistory()
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, list)
	})

	mux.HandleFunc("/api/undo", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
			return
		}
		var body struct {
			RunID string `json:"runId"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.RunID == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "유효한 runId가 필요합니다."})
			return
		}
		res, err := organizer.UndoRun(body.RunID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, res)
	})

	mux.HandleFunc("/api/open-folder", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
			return
		}
		var body struct {
			Path string `json:"path"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body.Path == "" {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "경로가 비어 있습니다."})
			return
		}
		if err := organizer.OpenFolder(body.Path); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/open-manual", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
			return
		}
		manualPath, ok := organizer.FindManualPath()
		if !ok {
			writeJSON(w, http.StatusNotFound, map[string]string{"error": "사용 설명서 PDF 파일을 찾을 수 없습니다."})
			return
		}
		if err := organizer.OpenFile(manualPath); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "사용 설명서 열기 실패: " + err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": manualPath})
	})

	mux.HandleFunc("/api/window-state", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "Method not allowed"})
			return
		}
		var wb organizer.WindowBounds
		if err := json.NewDecoder(r.Body).Decode(&wb); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		if err := organizer.SaveWindowBounds(wb); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/heartbeat", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Hidden bool `json:"hidden"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		resetHeartbeat(body.Hidden)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/closing", func(w http.ResponseWriter, r *http.Request) {
		scheduleClosing(1500 * time.Millisecond)
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
	})

	mux.HandleFunc("/api/shutdown", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
		go func() {
			time.Sleep(300 * time.Millisecond)
			exitProcess()
		}()
	})

	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/", http.FileServer(http.FS(sub)))

	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/closing" && r.URL.Path != "/api/shutdown" && r.URL.Path != "/api/heartbeat" {
			activeReqs.Add(1)
			defer activeReqs.Add(-1)
		}
		mux.ServeHTTP(w, r)
	})

	ln, err := net.Listen("tcp", *addrFlag)
	if err != nil {
		log.Fatalf("서버 시작 실패: %v", err)
	}
	url := fmt.Sprintf("http://%s", ln.Addr().String())
	fmt.Printf("CAD/CAM/CAE 파일 정리 도구 실행 중: %s\n", url)

	if !*noBrowser {
		cfg := organizer.LoadConfig()
		go func() {
			time.Sleep(250 * time.Millisecond)
			_ = organizer.OpenAppWindow(url, cfg.Window)
		}()
	}

	srv := &http.Server{Handler: handler}
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
