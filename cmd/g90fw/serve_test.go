package main

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestThePageWithItsReleaseOrAnother(t *testing.T) {
	t.Parallel()
	web, other := t.TempDir(), filepath.Join(t.TempDir(), "G90_Refit_v9.9.json")
	for path, text := range map[string]string{filepath.Join(web, "index.html"): "the page", filepath.Join(web, "firmware", "refit.json"): "its own", other: "another"} {
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		files      []string
		path, want string
	}{{nil, "/", "the page"}, {nil, "/firmware/refit.json", "its own"}, {[]string{other}, "/", "the page"}, {[]string{other}, "/firmware/refit.json", "another"}} {
		answer := httptest.NewRecorder()
		flasher(web, c.files).ServeHTTP(answer, httptest.NewRequest("GET", c.path, nil))
		if got := answer.Body.String(); got != c.want || answer.Header().Get("Cache-Control") != "no-cache" {
			t.Errorf("%s with %v: got %q, want %q, and the browser may keep it: %v", c.path, c.files, got, c.want, answer.Header())
		}
	}
}
