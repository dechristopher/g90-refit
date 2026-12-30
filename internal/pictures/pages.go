package pictures

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"time"

	"github.com/chromedp/chromedp"

	"github.com/dechristopher/g90-refit/internal/browser"
)

// Composed is one of these: its name, its file, and what makes it. root: the folder of the project.
type Composed struct {
	Name, File string
	Make       func(ctx context.Context, root string) ([]byte, error)
}

// Pages are the pictures that are made of others, or of a page, by their files. They need a browser.
var Pages = []Composed{{"zoom", "docs/images/zoom.gif", readmeFilm}, {"flasher", "docs/images/flasher.png", flasher}, {"banner", "docs/images/banner.png", banner},
	{"share", "web/share.png", share}}

// flasher is the page itself, with the release that is in web/firmware.
func flasher(ctx context.Context, root string) ([]byte, error) {
	return shot(ctx, root, "web/", "", 1240, 900, 1.5)
}

// placed puts pictures of the radio on a page.
func placed(at []picture) (html string) {
	for _, p := range at {
		html += fmt.Sprintf(`<img src="/docs/images/%s.png" style="left:%dpx;top:%dpx;width:%dpx">`, p.name, p.x, p.y, p.width)
	}
	return html
}

type picture struct {
	name        string
	x, y, width int
}

// banner is the head of the README.
func banner(ctx context.Context, root string) ([]byte, error) {
	return shot(ctx, root, "picture.html", `<!doctype html><link rel="stylesheet" href="/web/style.css"><style>
		body::before { height: 420px; mask-image: none; } body > img { position: absolute; border-radius: 13px; box-shadow: 0 0 0 1px #4a4a4a, 0 14px 40px #000a; }
		div { position: absolute; left: 60px; top: 92px; text-align: left; }
		.lead { margin: 30px 0 0; font-size: 24px; line-height: 1.45; } .eyebrow { margin-top: 28px; }</style>
		<div><img src="/web/logo.svg" width="411" height="100"><p class="lead">An open-source patch set<br>for the Xiegu G90</p><p class="eyebrow">Refit 2.0 for OEM 1.81</p><p>by KF1BER</p></div>`+
		placed([]picture{{"swr-bands", 560, 34, 312}, {"refit-main", 928, 34, 312}, {"cw-focus", 702, 92, 396}}), 1280, 420, 2)
}

// share is what a link to the flasher looks like when somebody posts it.
func share(ctx context.Context, root string) ([]byte, error) {
	return shot(ctx, root, "picture.html", `<!doctype html><link rel="stylesheet" href="/web/style.css"><style>
		body::before { height: 630px; mask-image: none; } body { overflow: hidden; text-align: center; } .logo { margin: 66px auto 0; } .lead { margin: 28px auto 0; font-size: 28px; }
		body > img:not(.logo) { position: absolute; border-radius: 13px; box-shadow: 0 0 0 1px #4a4a4a, 0 14px 40px #000a; }</style>
		<img class="logo" src="/web/logo.svg" width="452" height="110"><p class="lead">An open-source patch set for the Xiegu G90</p>`+
		placed([]picture{{"swr-bands", 92, 330, 330}, {"refit-main", 778, 330, 330}, {"cw-focus", 386, 292, 428}}), 1200, 630, 1)
}

// shot is a picture of a page: one of ours, or this text. The radio is not there.
func shot(ctx context.Context, root, path, html string, width, height int, scale float64) ([]byte, error) {
	address, stop := browser.Serve(root, map[string]string{"picture.html": html})
	defer stop()
	data, err := browser.Picture(ctx, width, height, scale, browser.OnEveryPage("Object.defineProperty(navigator, 'serial', { value: { getPorts: async () => [] } })"),
		chromedp.Navigate(address+path), chromedp.Evaluate[chromedp.Void]("document.fonts.ready", chromedp.EvalAwaitPromise), chromedp.Sleep(900*time.Millisecond))
	if err != nil {
		return nil, err
	}
	p, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return PNG(few(p))
}

// readmeFilm is the film "zoom" for the README, which cannot play those of the page: the dial turns, and one sees less and less of the band.
func readmeFilm(ctx context.Context, root string) ([]byte, error) {
	folder := filepath.Join(root, "web", "films")
	list, err := os.ReadFile(filepath.Join(folder, "zoom.json"))
	if err != nil {
		return nil, err
	}
	var order []int
	if err := json.Unmarshal(list, &order); err != nil {
		return nil, err
	}
	file, err := os.ReadFile(filepath.Join(folder, "zoom.webp"))
	if err != nil {
		return nil, err
	}
	text, err := browser.ToPNG(ctx, file)
	if err != nil {
		return nil, err
	}
	sheet, err := png.Decode(bytes.NewReader(text))
	if err != nil {
		return nil, err
	}
	out, last := &gif.GIF{}, (*image.NRGBA)(nil)
	for n := 0; n < len(order); n += 2 {
		frame := on(framed(sheet.(interface {
			SubImage(image.Rectangle) image.Image
		}).SubImage(place(order[n])), 2, 10), color.NRGBA{13, 17, 23, 255}) // GitHub's own dark
		part := changed(last, frame)
		out.Image = append(out.Image, few(frame.SubImage(part)).(*image.Paletted))
		out.Delay = append(out.Delay, (order[n+1]+5)/10)
		out.Disposal = append(out.Disposal, gif.DisposalNone)
		last = frame
	}
	var made bytes.Buffer
	err = gif.EncodeAll(&made, out)
	return made.Bytes(), err
}

// changed is the smallest part of a picture that has all that is new.
func changed(before, now *image.NRGBA) (part image.Rectangle) {
	if before == nil {
		return now.Bounds()
	}
	for y := range now.Bounds().Dy() {
		for x := range now.Bounds().Dx() {
			if before.NRGBAAt(x, y) != now.NRGBAAt(x, y) {
				part = part.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return part
}
