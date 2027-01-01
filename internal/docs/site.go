package docs

import (
	"bytes"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	gmhtml "github.com/yuin/goldmark/renderer/html"

	"github.com/dechristopher/g90-refit/internal/firmware"
)

// The guide and the instructions are pages of the flasher's site, too, so that nobody needs another one to read them.

const (
	flasherAt = "https://g90refit.com/"
	sourcesAt = "https://github.com/dechristopher/g90-refit/blob/HEAD/docs/"
)

// site has the pages by the names of their files in docs/, and what the links to them say.
var site = []struct{ name, link string }{{"guide", "Guide"}, {"install", "Install"}}

var (
	title    = regexp.MustCompile(`(?s)^<h1[^>]*>(.*?)</h1>\s*`)
	contents = regexp.MustCompile(`(?s)<ul>\s*(<li><a href="#[^"]*">[^<]*</a></li>\s*)+</ul>\s*`)
	chapter  = regexp.MustCompile(`<h2 id="([^"]*)">(.*?)</h2>`)
	heading  = regexp.MustCompile(`<h([23]) id="([^"]*)">(.*?)</h[23]>`)
	table    = regexp.MustCompile(`(?s)<table>.*?</table>`)
	heads    = regexp.MustCompile(`<th[^>]*>(.*?)</th>`)
	cells    = regexp.MustCompile(`<td[^>]*>`)
	screen   = regexp.MustCompile(`<img ([^>]*?)src="images/([a-z-]+)\.png"[^>]*?alt="([^"]*)"[^>]*>`)
	toDocs   = regexp.MustCompile(`href="([a-z]+)\.md(#[^"]*)?"`)
	cleared  = regexp.MustCompile(`<p>\s*<br clear="right"[^>]*>\s*</p>\s*|<br clear="right"[^>]*>\s*`)
	alone    = regexp.MustCompile(`(?s)<p>\s*(<img class="screen right"[^>]*>)\s*</p>`)
)

// Site makes these pages, by name. It needs nothing of Xiegu's.
func Site(p firmware.Project) (map[string]string, error) {
	out := map[string]string{}
	for _, page := range site {
		text, err := os.ReadFile(filepath.Join(p.Root, "docs", page.name+".md"))
		if err != nil {
			return nil, err
		}
		if out[page.name+".html"], err = sitePage(page.name, text); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func sitePage(name string, markdown []byte) (string, error) {
	var made bytes.Buffer
	reader := goldmark.New(goldmark.WithExtensions(extension.Table), goldmark.WithParserOptions(parser.WithAutoHeadingID()), goldmark.WithRendererOptions(gmhtml.WithUnsafe()))
	if err := reader.Convert(markdown, &made); err != nil {
		return "", err
	}
	text := made.String()
	head := title.FindStringSubmatch(text)
	if head == nil {
		return "", fmt.Errorf("%s.md does not begin with a title", name)
	}
	text = text[len(head[0]):]
	if at := contents.FindStringIndex(text); at != nil { // the page has a list of its own
		text = text[:at[0]] + text[at[1]:]
	}
	text = cleared.ReplaceAllString(text, "")
	text = screen.ReplaceAllStringFunc(text, func(img string) string {
		part, class := screen.FindStringSubmatch(img), "screen"
		if strings.Contains(part[1], `align="right"`) {
			class += " right"
		}
		return fmt.Sprintf(`<img class="%s" src="screens/%s.webp" width="320" height="256" loading="lazy" alt="%s">`, class, part[2], part[3])
	})
	text = alone.ReplaceAllString(text, "$1")
	text = table.ReplaceAllStringFunc(text, func(t string) string { // on a phone each cell says what it is
		names, n := heads.FindAllStringSubmatch(t, -1), 0
		return cells.ReplaceAllStringFunc(t, func(string) string {
			n++
			return fmt.Sprintf(`<td data-is="%s">`, names[(n-1)%len(names)][1])
		})
	})
	text = strings.ReplaceAll(text, `href="`+flasherAt+`"`, `href="./"`)
	text = toDocs.ReplaceAllStringFunc(text, func(link string) string {
		part := toDocs.FindStringSubmatch(link)
		for _, p := range site {
			if p.name == part[1] {
				return fmt.Sprintf(`href="%s.html%s"`, part[1], part[2])
			}
		}
		return fmt.Sprintf(`href="%s%s.md%s"`, sourcesAt, part[1], part[2])
	})
	links, chapters := "", ""
	for _, p := range site {
		here := ""
		if p.name == name {
			here = ` aria-current="page"`
		}
		links += fmt.Sprintf(`<a href="%s.html"%s>%s</a>`, p.name, here, p.link)
	}
	at := chapter.FindAllStringSubmatchIndex(text, -1)
	for n, c := range at {
		end := len(text)
		if n+1 < len(at) {
			end = at[n+1][0]
		}
		parts := ""
		if all := heading.FindAllStringSubmatch(text[c[1]:end], -1); len(all) > 5 { // one to look something up in, and not to read from beginning to end
			for _, p := range all {
				parts += fmt.Sprintf(`<li><a href="#%s">%s</a></li>`, p[2], p[3])
			}
			parts = "<ul>" + parts + "</ul>"
		}
		chapters += fmt.Sprintf(`<li><a href="#%s">%s</a>%s</li>`, text[c[2]:c[3]], text[c[4]:c[5]], parts)
	}
	text = heading.ReplaceAllString(text, `<h$1 id="$2">$3 <a class="link-here" href="#$2" aria-label="Link to: $3">#</a></h$1>`)
	return fmt.Sprintf(sitePageIs, name, html.EscapeString(html.UnescapeString(head[1])), policy, links, chapters, head[1], strings.TrimSpace(text)), nil
}

// policy is that of all pages: nothing comes from another address, and only what web/js/stats.js counts goes to one.
const policy = `<meta http-equiv="Content-Security-Policy" content="default-src 'none'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self'; connect-src 'self' https://bits.rollstone.net; base-uri 'none'; form-action 'none'">`

const sitePageIs = `<!doctype html>
<!-- Made by ` + "`" + Command + "`" + ` from docs/%s.md. Change that, and run it again. -->
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s · G90 Refit</title>
%s
<meta name="theme-color" content="#1a1a1a">
<link rel="icon" href="icon.svg">
<link rel="preload" href="fonts/poppins-600.woff2" as="font" type="font/woff2" crossorigin>
<link rel="preload" href="fonts/open-sans.woff2" as="font" type="font/woff2" crossorigin>
<link rel="stylesheet" href="style.css">
<link rel="stylesheet" href="text.css">
</head>
<body>
<a class="skip" href="#text">Skip to the text</a>
<header>
  <a class="brand" href="./"><img src="logo.svg" alt="G90 Refit" width="111" height="27"></a>
  <nav aria-label="Site"><a href="./">Flasher</a>%s<a href="https://github.com/dechristopher/g90-refit">GitHub</a></nav>
</header>
<main class="text">
<nav class="chapters" aria-label="On this page"><details open><summary>On this page<span></span></summary><ul>%s</ul></details></nav>
<script src="js/text.js"></script>
<article id="text">
<h1>%s</h1>
%s
</article>
</main>
<footer>
  <nav class="ways" aria-label="Site and project"><a href="./">Flasher</a><a href="guide.html">Guide</a><a href="install.html">Installing and going back</a><a href="https://github.com/dechristopher/g90-refit/releases">Releases</a><a href="https://github.com/dechristopher/g90-refit/issues/new/choose">Report a problem</a></nav>
  <p class="sign">73 de KF1BER</p>
  <p>Refit is open source under the <a href="https://github.com/dechristopher/g90-refit/blob/HEAD/LICENSE">GPL-3.0</a>. It is not affiliated with Xiegu.</p>
</footer>
<script type="module" src="js/stats.js"></script>
</body>
</html>
`
