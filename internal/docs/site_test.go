package docs

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/dechristopher/g90-refit/internal/check"
	"github.com/dechristopher/g90-refit/internal/firmware"
)

func project(t testing.TB) firmware.Project {
	t.Helper()
	p, err := firmware.Find(".")
	check.That(t, err == nil, "%v", err)
	return p
}

// fileOf is a file of the site.
func fileOf(t testing.TB, name string) string {
	t.Helper()
	text, err := os.ReadFile(filepath.Join(project(t).Root, "web", name))
	check.That(t, err == nil, "%v", err)
	return string(text)
}

// The site has copies of docs/...
func TestTheGuideOfTheSiteIsUpToDate(t *testing.T) {
	t.Parallel()
	pages, err := Site(project(t))
	check.That(t, err == nil, "%v", err)
	for name, want := range pages {
		check.That(t, fileOf(t, name) == want, "%s is another one: go run ./cmd/docs guide makes it again", name)
	}
}

// ...and of what the patches say.
func TestTheMapOfTheSiteIsUpToDate(t *testing.T) {
	t.Parallel()
	d := read(t)
	changed, err := d.Changed()
	check.That(t, err == nil, "%v", err)
	want, _ := json.Marshal(changed)
	check.That(t, fileOf(t, "changed.json") == string(want)+"\n", "changed.json is another one: %s makes it again", Command)
}

// Nothing on the site comes from another address, and the browser makes sure of that.
func TestTheSiteNeedsNobodyElse(t *testing.T) {
	t.Parallel()
	from := regexp.MustCompile(`(?:src|srcset)="(?:https?:)?//[^"]*"|url\(["']?(?:https?:)?//[^)]*\)|@import[^;]*|from '(?:https?:)?//[^']*'|(?:fetch|import)\(['"` + "`" + `](?:https?:)?//[^)]*\)|<link (?:[^>]* )?href="(?:https?:)?//[^"]*"`)
	seen := 0
	err := filepath.WalkDir(filepath.Join(project(t).Root, "web"), func(path string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() || strings.Contains(path, "/tests/") {
			return err
		}
		switch filepath.Ext(path) {
		case ".html", ".css", ".js":
			text, err := os.ReadFile(path)
			check.That(t, err == nil, "%v", err)
			check.Equal(t, len(from.FindAllString(string(text), -1)), 0, "%s has %q", path, from.FindAllString(string(text), -1))
			if filepath.Ext(path) == ".html" {
				check.That(t, strings.Contains(string(text), policy), "%s has another policy than the rest", path)
				seen++
			}
		}
		return nil
	})
	check.That(t, err == nil && seen == 4, "%d pages: %v", seen, err)
}

// These files are for Cloudflare. Without "serial", the page finds no cable, and only on the real site.
func TestTheSiteOnCloudflare(t *testing.T) {
	t.Parallel()
	check.That(t, strings.Contains(fileOf(t, "_headers"), "\n  Permissions-Policy: serial=(self), "), "the page may not use the cable")
	for _, name := range []string{"/tests/", "/package.json"} {
		check.That(t, strings.Contains(fileOf(t, ".assetsignore"), "\n"+name+"\n"), "%s would be on the site", name)
	}
	first := strings.Count(fileOf(t, "_redirects"), "\n/ /index.html 200\n")
	check.Equal(t, first, 1, "without this, there is nothing at the address of the site")
	// Cloudflare sends this page for every address that does not exist, however deep it is.
	for _, link := range regexp.MustCompile(` (?:href|src)="([^"]*)"`).FindAllStringSubmatch(fileOf(t, "404.html"), -1) {
		if strings.HasPrefix(link[1], "https://") {
			continue
		}
		name, ok := strings.CutPrefix(link[1], "/")
		check.That(t, ok, "%s only works at the top", link[1])
		_, err := os.Stat(filepath.Join(project(t).Root, "web", name))
		check.That(t, err == nil, "%v", err)
	}
}

// A page that is shared, the README and the Worker all have the address of the site.
func TestTheAddressOfTheSite(t *testing.T) {
	t.Parallel()
	host := strings.Trim(strings.TrimPrefix(flasherAt, "https:"), "/")
	for name, want := range map[string]string{
		"README.md": `href="` + flasherAt + `"`, "docs/install.md": "(" + flasherAt + ")", "web/index.html": `property="og:url" content="` + flasherAt + `"`,
		"worker/wrangler.toml": `pattern = "` + host + `/*"`, ".github/workflows/site.yml": "url: " + flasherAt,
	} {
		text, err := os.ReadFile(filepath.Join(project(t).Root, filepath.FromSlash(name)))
		check.That(t, err == nil && strings.Contains(string(text), want), "%s has no %s: %v", name, want, err)
		check.That(t, !strings.Contains(string(text), "github.io"), "%s has an old address", name)
	}
	check.That(t, strings.Contains(fileOf(t, "index.html"), `property="og:image" content="`+flasherAt+`share.png"`), "the picture for links is somewhere else")
}

// Each link inside the site leads to a page, a file or a chapter that is there.
func TestTheLinksOfTheSite(t *testing.T) {
	t.Parallel()
	links, ids := regexp.MustCompile(` (?:href|src)="([^"]*)"`), regexp.MustCompile(` id="([^"]*)"`)
	has := map[string]map[string]bool{}
	pages := []string{"index.html", "guide.html", "install.html"}
	for _, page := range pages {
		has[page] = map[string]bool{"": true, "top": true}
		for _, id := range ids.FindAllStringSubmatch(fileOf(t, page), -1) {
			check.That(t, !has[page][id[1]] || id[1] == "", "%s has two %s", page, id[1])
			has[page][id[1]] = true
		}
	}
	for _, page := range pages {
		count := 0
		for _, link := range links.FindAllStringSubmatch(fileOf(t, page), -1) {
			if strings.HasPrefix(link[1], "https://") {
				check.That(t, !strings.HasSuffix(link[1], "guide.md") && !strings.HasSuffix(link[1], "install.md"), "%s leads away to %s", page, link[1])
				continue
			}
			name, id, _ := strings.Cut(link[1], "#")
			switch name {
			case "":
				name = page
			case "./":
				name = "index.html"
			}
			if has[name] == nil {
				_, err := os.Stat(filepath.Join(project(t).Root, "web", name))
				check.That(t, err == nil && id == "", "%s: %v", page, err)
			} else {
				check.That(t, has[name][id], "%s: there is no %s", page, link[1])
			}
			count++
		}
		check.That(t, count > 10, "%s has %d links", page, count)
	}
}

// A link to a form for an issue names its file. If the file is not there, GitHub shows an empty issue and says nothing.
func TestTheFormsForIssuesAreThere(t *testing.T) {
	t.Parallel()
	form, count := regexp.MustCompile(`issues/new\?template=([a-z.]+)`), 0
	for _, pattern := range []string{"*.md", "docs/*.md", "docs/releases/*.md", "web/*.html", "web/js/*.js"} {
		files, _ := filepath.Glob(filepath.Join(project(t).Root, filepath.FromSlash(pattern)))
		check.That(t, len(files) > 0, "there is no %s", pattern)
		for _, file := range files {
			text, err := os.ReadFile(file)
			check.That(t, err == nil, "%v", err)
			for _, found := range form.FindAllStringSubmatch(string(text), -1) {
				_, err := os.Stat(filepath.Join(project(t).Root, ".github", "ISSUE_TEMPLATE", found[1]))
				check.That(t, err == nil, "%s: %v", file, err)
				count++
			}
		}
	}
	check.That(t, count >= 3, "%d links", count)
}

// hasFile tells if a release has this file, which may be gone by now. The one that is being made has no tag yet, so that is what is here. A copy of the
// repository without its tags, as GitHub's checks have it, knows nothing about the older ones.
func hasFile(t *testing.T, tag, file string) bool {
	root := project(t).Root
	if exec.Command("git", "-C", root, "rev-parse", "--verify", "--quiet", "refs/tags/"+tag).Run() == nil {
		return exec.Command("git", "-C", root, "cat-file", "-e", tag+":"+file).Run() == nil
	}
	version, err := project(t).Version()
	check.That(t, err == nil, "%v", err)
	_, err = os.Stat(filepath.Join(root, filepath.FromSlash(file)))
	return err == nil || tag != "v"+version
}

// GitHub shows the text of a release far from the repository, so its links are complete addresses. The pictures and pages come from its own tag: they stay
// as they were then.
func TestTheTextsOfTheReleases(t *testing.T) {
	t.Parallel()
	texts, _ := filepath.Glob(filepath.Join(project(t).Root, "docs", "releases", "v*.md"))
	check.That(t, len(texts) > 0, "there is none")
	links := regexp.MustCompile(`(?:src="|href="|\]\()([^")]*)`)
	ours := regexp.MustCompile(`^https://(?:raw\.githubusercontent\.com/dechristopher/g90-refit|github\.com/dechristopher/g90-refit/blob)/([^/]*)/([^#]*)`)
	for _, path := range texts {
		text, err := os.ReadFile(path)
		check.That(t, err == nil, "%v", err)
		tag, pictures := strings.TrimSuffix(filepath.Base(path), ".md"), 0
		for _, link := range links.FindAllStringSubmatch(string(text), -1) {
			check.That(t, strings.HasPrefix(link[1], "https://"), "%s: %s leads nowhere on GitHub", tag, link[1])
			if file := ours.FindStringSubmatch(link[1]); file != nil {
				check.That(t, file[1] == tag && hasFile(t, tag, file[2]), "%s: %s is not there", tag, link[1])
				pictures++
			}
			if at, onSite := strings.CutPrefix(link[1], flasherAt); onSite {
				page, id, _ := strings.Cut(at, "#")
				if page == "" {
					page = "index.html"
				}
				_, err := os.Stat(filepath.Join(project(t).Root, "web", page))
				check.That(t, err == nil, "%s: %v", tag, err)
				check.That(t, id == "" || strings.Contains(fileOf(t, page), ` id="`+id+`"`), "%s: there is no %s", tag, link[1])
			}
		}
		check.That(t, pictures > 0, "%s has no pictures", tag)
		check.That(t, strings.Contains(string(text), "`G90_Refit_"+tag+".json`"), "%s names another file", tag)
	}
}

func TestATableOnAPhoneSaysWhatEachCellIs(t *testing.T) {
	t.Parallel()
	page, err := sitePage("guide", []byte("# A & B\n\nText.\n\n- [C](#c-d)\n\n## C d\n\n| E | F |\n|---|---|\n| [g](install.md#h) | i |\n| <img src=\"images/start.png\" width=\"4\" alt=\"j\"> | [k](findings.md) |\n"))
	check.That(t, err == nil, "%v", err)
	for _, want := range []string{"<title>A &amp; B · G90 Refit</title>", `<li><a href="#c-d">C d</a></li>`, `<h2 id="c-d">C d <a class="link-here" href="#c-d" aria-label="Link to: C d">#</a></h2>`, `<td data-is="E"><a href="install.html#h">g</a></td>`, `<td data-is="F">i</td>`,
		`<img class="screen" src="screens/start.webp" width="320" height="256" loading="lazy" alt="j">`, `href="` + sourcesAt + `findings.md"`} {
		check.That(t, strings.Contains(page, want), "there is no %s in %s", want, page)
	}
	check.Equal(t, strings.Count(page, "#c-d"), 2, "the list of the page itself is still there")
	_, err = sitePage("guide", []byte("Text."))
	check.That(t, err != nil, "a page without a title")
}
