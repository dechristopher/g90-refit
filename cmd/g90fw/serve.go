package main

import (
	"fmt"
	"net"
	"net/http"
	"path/filepath"

	"github.com/dechristopher/g90-refit/internal/firmware"
)

// serve has the page of the flasher for browsers on this computer. files: another release than web/firmware/refit.json, if there is one.
func serve(p firmware.Project, files []string) error {
	listener, err := net.Listen("tcp", "127.0.0.1:"+*port)
	if err != nil {
		return err
	}
	fmt.Printf("Open http://localhost:%d in Chrome, Edge or Firefox. Ctrl+C ends this.\n", listener.Addr().(*net.TCPAddr).Port)
	return http.Serve(listener, flasher(filepath.Join(p.Root, "web"), files))
}

func flasher(web string, files []string) http.Handler {
	mux := http.NewServeMux()
	page := http.FileServer(http.Dir(web))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache") // so a change is there with the next look at the page
		page.ServeHTTP(w, r)
	})
	if len(files) > 0 {
		mux.HandleFunc("/firmware/refit.json", func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-cache")
			http.ServeFile(w, r, files[0])
		})
	}
	return mux
}
