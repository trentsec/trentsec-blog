package main

import (
	"bufio"
	"bytes"
	"fmt"
	"io/fs"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

// preview serves the last successful build from memory.
type preview struct{ site atomic.Pointer[Site] }

func (p *preview) rebuild(root string) {
	s, err := buildSite(root, true)
	if err != nil {
		log.Printf("build failed (still serving the last good build): %v", err)
		return
	}
	p.site.Store(s)
	log.Printf("built %d files", len(s.files))
}

func serve(root, addr string) error {
	listener, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	p := &preview{}
	last := snapshot(root)
	p.rebuild(root)
	go func() {
		// Polling is plenty for a blog and avoids a file-watcher dependency.
		for range time.Tick(500 * time.Millisecond) {
			if now := snapshot(root); now != last {
				last = now
				p.rebuild(root)
			}
		}
	}()
	log.Printf("preview (drafts included) on http://%s - Ctrl+C to stop", listener.Addr())
	server := &http.Server{Handler: p, ReadHeaderTimeout: 5 * time.Second}
	return server.Serve(listener)
}

// snapshot changes whenever a watched file is added, removed or modified.
func snapshot(root string) string {
	var b strings.Builder
	for _, name := range []string{"config.yaml", "content", "templates", "static"} {
		filepath.WalkDir(filepath.Join(root, name), func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			if info, err := os.Lstat(path); err == nil {
				fmt.Fprintln(&b, path, info.Size(), info.ModTime().UnixNano())
			}
			return nil
		})
	}
	return b.String()
}

func (p *preview) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s := p.site.Load()
	if s == nil {
		http.Error(w, "The first build failed; see the terminal.", http.StatusServiceUnavailable)
		return
	}
	setHeaders(w.Header(), s.files["_headers"])
	w.Header().Set("Cache-Control", "no-store")
	if s.BasePath != "/" && (r.URL.Path == "/" || r.URL.Path+"/" == s.BasePath) {
		http.Redirect(w, r, s.BasePath, http.StatusFound)
		return
	}

	name, ok := strings.CutPrefix(r.URL.EscapedPath(), s.BasePath)
	if name == "" || strings.HasSuffix(name, "/") {
		name += "index.html"
	}
	data, found := s.files[name]
	status := http.StatusOK
	if !ok || !found || name == "_headers" {
		if _, dir := s.files[name+"/index.html"]; ok && dir {
			http.Redirect(w, r, s.BasePath+name+"/", http.StatusMovedPermanently)
			return
		}
		name, data, status = "404.html", s.files["404.html"], http.StatusNotFound
	}
	kind := mime.TypeByExtension(path.Ext(name))
	switch {
	case name == "feed.xml":
		kind = "application/rss+xml; charset=utf-8"
	case path.Ext(name) == ".woff2":
		kind = "font/woff2" // not in every system's MIME table
	}
	if kind != "" {
		w.Header().Set("Content-Type", kind)
	}
	w.WriteHeader(status)
	w.Write(data)
}

// setHeaders applies the "/*" block of _headers, so the preview runs under the
// same Content-Security-Policy as the deployed site.
func setHeaders(h http.Header, file []byte) {
	all := false
	lines := bufio.NewScanner(bytes.NewReader(file))
	for lines.Scan() {
		line := lines.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if line[0] != ' ' && line[0] != '\t' {
			all = strings.TrimSpace(line) == "/*"
		} else if key, value, ok := strings.Cut(strings.TrimSpace(line), ":"); ok && all {
			h.Set(key, strings.TrimSpace(value))
		}
	}
}
