// Package browser runs a page of ours in a real browser that nobody sees: for the tests of the flasher, and for the pictures and films that are made of
// its pages.
package browser

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// ErrNone is for a computer without a browser that can do this.
var ErrNone = errors.New("there is no Chromium or Chrome. Install one, or name it in $G90_BROWSER")

// find is the browser to use: $G90_BROWSER, or the first that is there. Any that is made from Chromium will do.
func find() (string, error) {
	if name := os.Getenv("G90_BROWSER"); name != "" {
		return exec.LookPath(name)
	}
	names := []string{"chrome-headless-shell", "headless-shell", "headless_shell", "chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "chrome"}
	if runtime.GOOS == "darwin" {
		for _, name := range []string{"Chromium", "Google Chrome", "Brave Browser", "Microsoft Edge"} {
			names = append(names, "/Applications/"+name+".app/Contents/MacOS/"+name)
		}
	}
	home, _ := os.UserHomeDir()
	for _, cache := range []string{".cache", "Library/Caches"} { // where Playwright has them
		found, _ := filepath.Glob(filepath.Join(home, cache, "ms-playwright/chromium_headless_shell-*/*/*headless*shell"))
		slices.Reverse(found)
		names = append(names, found...)
	}
	for _, name := range names {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", ErrNone
}

// Start starts one, with a profile of its own that is empty. A chromedp.NewContext below this one is a new tab. It is over when stop is called.
func Start() (ctx context.Context, stop func(), err error) {
	path, err := find()
	if err != nil {
		return nil, nil, err
	}
	options := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.ExecPath(path))
	if os.Geteuid() == 0 { // as in a container, where the browser cannot make a sandbox of its own
		options = append(options, chromedp.NoSandbox)
	}
	ctx, end := chromedp.NewExecAllocator(context.Background(), options...)
	ctx, close := chromedp.NewContext(ctx)
	stop = func() { close(); end() }
	if err := chromedp.Do(ctx); err != nil {
		stop()
		return nil, nil, err
	}
	return ctx, stop, nil
}

// Serve has a folder on this computer only, and some more pages by their paths. It returns its address, with a / at the end.
func Serve(dir string, pages map[string]string) (address string, stop func()) {
	mux := http.NewServeMux()
	mux.Handle("/", http.FileServer(http.Dir(dir)))
	for path, text := range pages {
		mux.HandleFunc("/"+path, func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, text) })
	}
	server := httptest.NewServer(mux)
	return server.URL + "/", server.Close
}

// OnEveryPage runs this before anything that a page itself has.
func OnEveryPage(script string) chromedp.Action[chromedp.Void] {
	return func(ctx context.Context, t *chromedp.Target) (none chromedp.Void, err error) {
		_, err = cdp.Call(ctx, t, page.AddScriptToEvaluateOnNewDocument, page.AddScriptToEvaluateOnNewDocumentParams{Source: script})
		return none, err
	}
}

// Picture is one of what a tab shows after these steps. scale: so many pixels of the file for one of the page, in each direction.
func Picture(ctx context.Context, width, height int, scale float64, steps ...chromedp.Action[chromedp.Void]) ([]byte, error) {
	tab, end := chromedp.NewContext(ctx)
	defer end()
	size := chromedp.EmulateViewport(int64(width), int64(height), chromedp.EmulateScale(scale))
	if err := chromedp.Do(tab, append([]chromedp.Action[chromedp.Void]{size}, steps...)...); err != nil {
		return nil, err
	}
	return chromedp.Run(tab, chromedp.CaptureScreenshot())
}

// WebP makes such a file of a PNG, without loss if the quality is 1, and ToPNG makes a PNG of it again. Go has nothing that writes WebP, but every browser does.
func WebP(ctx context.Context, png []byte, quality float64) ([]byte, error) {
	return convert(ctx, png, "image/png", "image/webp", quality)
}
func ToPNG(ctx context.Context, webp []byte) ([]byte, error) {
	return convert(ctx, webp, "image/webp", "image/png", 1)
}

func convert(ctx context.Context, data []byte, from, to string, quality float64) ([]byte, error) {
	url, err := chromedp.Run(ctx, chromedp.Evaluate[string](fmt.Sprintf(`(async () => {
		const picture = new Image();
		picture.src = 'data:%s;base64,%s';
		await picture.decode();
		const canvas = document.createElement('canvas');
		[canvas.width, canvas.height] = [picture.naturalWidth, picture.naturalHeight];
		canvas.getContext('2d').drawImage(picture, 0, 0);
		return canvas.toDataURL('%s', %g);
	})()`, from, base64.StdEncoding.EncodeToString(data), to, quality), chromedp.EvalAwaitPromise))
	if err != nil {
		return nil, err
	}
	made, ok := strings.CutPrefix(url, "data:"+to+";base64,")
	if !ok {
		return nil, fmt.Errorf("this browser cannot write %s", to)
	}
	return base64.StdEncoding.DecodeString(made)
}
