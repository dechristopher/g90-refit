// Command docs makes the parts of docs/ and web/ that come from the sources and from the firmware itself.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/dechristopher/g90-refit/internal/browser"
	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/docs"
	"github.com/dechristopher/g90-refit/internal/firmware"
	"github.com/dechristopher/g90-refit/internal/pictures"
)

const usage = `go run ./cmd/docs maps               docs/memory.md, docs/patches.md, the maps and diagrams in docs/images, and what web/ has of docs/ and patches/
go run ./cmd/docs guide              web/guide.html and web/install.html, from docs/guide.md and docs/install.md. "maps" does this, too
go run ./cmd/docs pictures [NAME...] docs/images: the screens of the radio, the banner and the page of the flasher, and the films of them in the README
go run ./cmd/docs films [NAME...]    web/films, web/screens and web/measured.json: what the page of the flasher shows
go run ./cmd/docs logo               patches/boot-head/logo.h: the logo on the start-up screen, from logo.svg

They need what a build needs, but the guide and the logo do not. The films, the banner and the page also need a browser: Chromium, Chrome, or the one that $G90_BROWSER names.
`

func main() {
	commands := map[string]func(firmware.Project, []string) error{"maps": makeMaps, "guide": makeGuide, "pictures": makePictures, "films": makeFilms, "logo": makeLogo}
	if len(os.Args) < 2 || commands[os.Args[1]] == nil {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	p, err := firmware.Find(".")
	if err == nil {
		err = commands[os.Args[1]](p, os.Args[2:])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func write(p firmware.Project, name string, data []byte) error {
	fmt.Printf("%s, %d bytes\n", name, len(data))
	return os.WriteFile(filepath.Join(p.Root, filepath.FromSlash(name)), data, 0o644)
}

func makeMaps(p firmware.Project, _ []string) error {
	d, err := docs.Read(p)
	if err != nil {
		return err
	}
	for folder, files := range map[string]map[string]string{"docs/": d.Pages(), "docs/images/": d.Pictures()} {
		for _, name := range slices.Sorted(maps.Keys(files)) {
			if err := write(p, folder+name, []byte(files[name])); err != nil {
				return err
			}
		}
	}
	if err := makeGuide(p, nil); err != nil {
		return err
	}
	changed, err := d.Changed()
	if err != nil {
		return err
	}
	text, err := json.Marshal(changed)
	if err != nil {
		return err
	}
	return write(p, "web/changed.json", append(text, '\n'))
}

// makeGuide writes the pages of the site that are made of docs/.
func makeGuide(p firmware.Project, _ []string) error {
	pages, err := docs.Site(p)
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(pages)) {
		if err := write(p, "web/"+name, []byte(pages[name])); err != nil {
			return err
		}
	}
	return nil
}

func makeLogo(p firmware.Project, _ []string) error {
	header, err := docs.Logo(p.Root)
	if err != nil {
		return err
	}
	return write(p, "patches/boot-head/logo.h", []byte(header))
}

func makePictures(p firmware.Project, names []string) error {
	screens := pictures.Screens()
	wanted := func(name string) bool { return len(names) == 0 || slices.Contains(names, name) }
	for _, name := range names {
		if !slices.Contains(screens, name) && !slices.ContainsFunc(pictures.Pages, func(p pictures.Composed) bool { return p.Name == name }) {
			return fmt.Errorf("there is no picture %s", name)
		}
	}
	for _, name := range screens {
		if !wanted(name) {
			continue
		}
		var screen image.Image
		if err := check.Outside(func(t testing.TB) { screen = pictures.Screen(t, name) }); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		data, err := pictures.PNG(screen)
		if err != nil {
			return err
		}
		if err := write(p, "docs/images/"+name+".png", data); err != nil {
			return err
		}
	}
	return inBrowser(func(ctx context.Context) error {
		for _, name := range pictures.Moving() {
			if !wanted(name) {
				continue
			}
			var film *pictures.Film
			if err := check.Outside(func(t testing.TB) { film = pictures.Move(t, name) }); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			data, err := film.WebP(ctx)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			if err := write(p, "docs/images/"+name+".webp", data); err != nil {
				return err
			}
			fmt.Printf("  %.1f s\n", film.Seconds())
		}
		for _, page := range pictures.Pages { // the banner is made of others
			if !wanted(page.Name) {
				continue
			}
			data, err := page.Make(ctx, p.Root)
			if err != nil {
				return fmt.Errorf("%s: %w", page.Name, err)
			}
			if err := write(p, page.File, data); err != nil {
				return err
			}
		}
		return nil
	})
}

func makeFilms(p firmware.Project, names []string) error {
	all := len(names) == 0
	if all {
		names = pictures.Films()
		var measured pictures.Measured
		if err := check.Outside(func(t testing.TB) { measured = pictures.Measure(t) }); err != nil {
			return err
		}
		if err := write(p, "web/measured.json", measured.JSON()); err != nil {
			return err
		}
	}
	return inBrowser(func(ctx context.Context) error {
		if all {
			if err := makeOnPage(ctx, p); err != nil {
				return err
			}
		}
		for _, name := range names {
			var film *pictures.Film
			if err := check.Outside(func(t testing.TB) { film = pictures.Take(t, name) }); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			sheet, order := film.Sheet()
			data, err := pictures.PNG(sheet)
			if err != nil {
				return err
			}
			if data, err = browser.WebP(ctx, data, 1); err != nil {
				return err
			}
			if err := write(p, "web/films/"+name+".webp", data); err != nil {
				return err
			}
			if err := write(p, "web/films/"+name+".json", pictures.List(order)); err != nil {
				return err
			}
			fmt.Printf("  %.1f s\n", film.Seconds())
		}
		return nil
	})
}

// makeOnPage writes the screens that the site shows as they are, a pixel for a pixel.
func makeOnPage(ctx context.Context, p firmware.Project) error {
	for _, name := range pictures.OnPage {
		var screen image.Image
		if err := check.Outside(func(t testing.TB) { screen = pictures.Plain(t, name) }); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		data, err := pictures.PNG(screen)
		if err != nil {
			return err
		}
		if data, err = browser.WebP(ctx, data, 1); err != nil {
			return err
		}
		if err := write(p, "web/screens/"+name+".webp", data); err != nil {
			return err
		}
	}
	return nil
}

func inBrowser(f func(ctx context.Context) error) error {
	ctx, stop, err := browser.Start()
	if err != nil {
		return err
	}
	defer stop()
	return f(ctx)
}
