package main

import (
	"embed"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"sync"
	"time"
)

//go:embed web/dist
var webFS embed.FS

//go:embed data/oui.json
var ouiJSON []byte

type SeenInfo struct {
	FirstSeen  string `json:"firstSeen"`
	LastSeen   string `json:"lastSeen"`
	LastOnline string `json:"lastOnline,omitempty"`
	IP         string `json:"ip,omitempty"`
	Vendor     string `json:"vendor,omitempty"`
	Type       string `json:"type,omitempty"`
	Hostname   string `json:"hostname,omitempty"`
}

type Store struct {
	mu   sync.Mutex
	path string
	Seen map[string]*SeenInfo `json:"seen"`
}

func loadStore(path string) *Store {
	s := &Store{path: path, Seen: map[string]*SeenInfo{}}
	b, err := os.ReadFile(path)
	if err == nil {
		_ = json.Unmarshal(b, s)
		if s.Seen == nil {
			s.Seen = map[string]*SeenInfo{}
		}
	}
	return s
}

func (s *Store) save() {
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return
	}
	_ = os.WriteFile(s.path, b, 0o600)
}

// update records the scan time into the seen history and decorates devices.
func (s *Store) update(res *ScanResult) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().Format("2006-01-02 15:04:05")
	for i := range res.Devices {
		d := &res.Devices[i]
		if d.MAC == "" {
			continue
		}
		info := s.Seen[d.MAC]
		if info == nil {
			info = &SeenInfo{FirstSeen: now}
			s.Seen[d.MAC] = info
		}
		info.LastSeen = now
		info.IP = d.IP
		info.Vendor = d.Vendor
		info.Type = d.Type
		if d.Hostname != "" {
			info.Hostname = d.Hostname
		} else if info.Hostname != "" {
			d.Hostname = info.Hostname
		}
		if d.Online {
			info.LastOnline = now
		}
		d.FirstSeen = info.FirstSeen
		d.LastOnline = info.LastOnline
		if !d.Online {
			d.LastSeen = info.LastOnline
		}
	}
	s.save()
}

type App struct {
	store  *Store
	ouiErr error

	scanMu sync.Mutex
	mu     sync.RWMutex
	last   *ScanResult
}

func (a *App) doScan() *ScanResult {
	a.scanMu.Lock()
	defer a.scanMu.Unlock()
	res := runScan()
	a.store.update(res)
	// hostnames restored from history can refine classification (e.g. Mac vs generic random-MAC device)
	ni := netInfo{Iface: res.Interface, IP: res.LocalIP, Gateway: res.Gateway}
	for i := range res.Devices {
		if res.Devices[i].Hostname != "" {
			classifyDevice(&res.Devices[i], ni)
		}
	}
	a.mu.Lock()
	a.last = res
	a.mu.Unlock()
	return res
}

func (a *App) state() *ScanResult {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.last
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func main() {
	addr := flag.String("addr", "127.0.0.1:8787", "监听地址（默认只绑本机回环）")
	dataDir := flag.String("data", "./data", "状态文件目录（记录首次/最近发现时间）")
	noScan := flag.Bool("no-scan", false, "启动时不自动扫描")
	flag.Parse()

	if err := loadOUI(); err != nil {
		log.Fatalf("加载 OUI 数据库失败: %v", err)
	}
	if st, err := os.Stat(*dataDir); err != nil || !st.IsDir() {
		_ = os.MkdirAll(*dataDir, 0o755)
	}
	app := &App{store: loadStore(filepath.Join(*dataDir, "seen.json"))}

	dist, err := fs.Sub(webFS, "web/dist")
	if err != nil {
		log.Fatal(err)
	}
	fileServer := http.FileServer(http.FS(dist))
	mux := http.NewServeMux()
	mux.HandleFunc("/api/state", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			http.Error(w, "method not allowed", 405)
			return
		}
		// If the startup scan is still running, wait for it instead of starting another.
		deadline := time.Now().Add(25 * time.Second)
		for {
			if st := app.state(); st != nil {
				writeJSON(w, st)
				return
			}
			if time.Now().After(deadline) {
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		writeJSON(w, app.doScan())
	})
	mux.HandleFunc("/api/scan", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", 405)
			return
		}
		writeJSON(w, app.doScan())
	})
	mux.HandleFunc("/api/health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"ok": true})
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		fileServer.ServeHTTP(w, r)
	})

	if !*noScan {
		go func() {
			start := time.Now()
			res := app.doScan()
			log.Printf("首次扫描完成：%d 台设备（在线 %d），用时 %.1fs", res.Summary.Total, res.Summary.Online, time.Since(start).Seconds())
		}()
	}

	log.Printf("家庭设备清单面板（只读）已启动： http://%s", *addr)
	if err := http.ListenAndServe(*addr, mux); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
