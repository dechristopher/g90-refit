package docs

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
)

// The pictures are SVG by hand, so that nothing has to be installed. Each is a dark card, as on the page of the flasher: it looks the same
// whether GitHub is light or dark.

const (
	width = 920.0
	edge  = 28.0

	back   = "#1a1a1a"
	raised = "#212121"
	border = "#383838"
	white  = "#ffffff"
	words  = "#d1d5db"
	soft   = "#9ca3af"
	xiegu  = "#6b7280"
	refit  = "#d28e05"
	stack  = "#338ced"
	ink    = "#1a1a1a"

	sans = "-apple-system, 'Segoe UI', Helvetica, Arial, sans-serif"
	mono = "ui-monospace, SFMono-Regular, Menlo, Consolas, monospace"
)

// kind is what a block of a map stands for, in the order of the legend.
type kind int

const (
	ofXiegu kind = iota
	ofRefit
	ofSometimes
	ofStack
	ofBootloader
	ofNobody
)

var looks = map[kind]struct{ name, fill, ink string }{
	ofXiegu:      {"Xiegu", xiegu, white},
	ofRefit:      {"Refit", refit, ink},
	ofSometimes:  {"Refit, at certain times", "url(#sometimes)", white},
	ofStack:      {"stack", stack, ink},
	ofBootloader: {"bootloader", "url(#boot)", white},
	ofNobody:     {"free", raised, soft},
}

func (r Region) kind() kind {
	switch r.name() {
	case "Xiegu":
		return ofXiegu
	case "bootloader":
		return ofBootloader
	case "stack":
		return ofStack
	case "free":
		return ofNobody
	}
	if r.Sometimes {
		return ofSometimes
	}
	return ofRefit
}

// n writes a number as short as possible, and f with one digit after the point.
func n(x float64) string { return strconv.FormatFloat(x, 'f', -1, 64) }
func f(x float64) string { return strconv.FormatFloat(x, 'f', 1, 64) }

var escape = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#x27;").Replace

// widthOf is near enough for a sans serif font: narrow letters count less.
func widthOf(text string, size float64) float64 {
	all := 0.0
	for _, c := range text {
		switch {
		case strings.ContainsRune("iljtfrI.,:;'|()! ", c):
			all += .3
		case strings.ContainsRune("mwMW", c):
			all += .86
		case c >= 'A' && c <= 'Z':
			all += .66
		default:
			all += .565
		}
	}
	return size * all
}

// card is a picture that grows downwards. y is where the next thing goes.
type card struct {
	parts        []string
	y            float64
	title, about string
	kinds        []kind // those that it has, for the legend
}

func newCard(title, about string) *card {
	c := &card{title: title, about: about}
	c.text(edge, 40, title, style{size: 17, fill: white, bold: true})
	c.text(edge, 60, about, style{size: 12.5, fill: soft})
	c.y = 84
	return c
}

func (c *card) add(format string, args ...any) {
	c.parts = append(c.parts, fmt.Sprintf(format, args...))
}

// style of a text. Without a size and a color it is 12, and that of words.
type style struct {
	size       float64
	fill       string
	middle     bool // x is that of its middle
	mono, bold bool
}

func (c *card) text(x, y float64, text string, s style) {
	if s.size == 0 {
		s.size = 12
	}
	if s.fill == "" {
		s.fill = words
	}
	more := ""
	if s.middle {
		more += ` text-anchor="middle"`
	}
	if s.mono {
		more += ` font-family="` + mono + `"`
	}
	if s.bold {
		more += ` font-weight="600"`
	}
	c.add(`<text x="%s" y="%s" font-size="%s" fill="%s"%s>%s</text>`, f(x), f(y), n(s.size), s.fill, more, escape(text))
}

// address is one in small letters below a map.
func (c *card) address(x, y float64, address int) {
	c.text(x, y, fmt.Sprintf("%#08x", address), style{size: 10, fill: soft, mono: true})
}

func (c *card) box(x, y, w, h float64, fill string, radius float64, stroke string) {
	if stroke != "" {
		stroke = ` stroke="` + stroke + `"`
	}
	c.add(`<rect x="%s" y="%s" width="%s" height="%s" rx="%s" fill="%s"%s/>`, f(x), f(y), f(max(w, 1)), f(h), f(min(radius, max(w, 1)/2)), fill, stroke)
}

// arrow goes along a path.
func (c *card) arrow(colour, format string, args ...any) {
	head := "arrow"
	if colour == white {
		head = "arrow-white"
	}
	c.add(`<path d="%s" fill="none" stroke="%s" stroke-width="1.5" marker-end="url(#%s)"/>`, path(format, args...), colour, head)
}

// path writes numbers into one: %v is one that is as short as possible.
func path(format string, args ...any) string {
	for i := range args {
		if x, ok := args[i].(float64); ok {
			args[i] = n(x)
		}
	}
	return fmt.Sprintf(format, args...)
}

// block is a region. Some of the card stays between two of them: usually 2.
func (c *card) block(x, y, w, h float64, k kind, gap float64) {
	if !slices.Contains(c.kinds, k) {
		c.kinds = append(c.kinds, k)
	}
	stroke := ""
	if k == ofNobody && w > 6 {
		stroke = border
	}
	c.box(x, y, w-min(gap, w/3), h, looks[k].fill, 3, stroke)
}

func (c *card) legend() {
	x := edge
	for _, k := range slices.Sorted(slices.Values(c.kinds)) {
		look, stroke := looks[k], ""
		if k == ofNobody {
			stroke = border
		}
		c.box(x, c.y+1, 11, 11, look.fill, 2, stroke)
		c.text(x+17, c.y+11, look.name, style{})
		x += 17 + widthOf(look.name, 12) + 24
	}
	c.y += 30
}

func (c *card) svg() string {
	height := n(math.Round(c.y + 6))
	stripes := func(id, ground, width, fill string) string {
		return fmt.Sprintf(`<pattern id="%s" width="7" height="7" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">`+
			`<rect width="7" height="7" fill="%s"/><rect width="%s" height="7" fill="%s"/></pattern>`, id, ground, width, fill)
	}
	point := func(id, fill string) string {
		return fmt.Sprintf(`<marker id="%s" viewBox="0 0 8 8" refX="7" refY="4" markerWidth="7" markerHeight="7" orient="auto-start-reverse">`+
			`<path d="M0 0L8 4L0 8z" fill="%s"/></marker>`, id, fill)
	}
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %s %s" width="%[1]s" height="%[2]s" role="img" aria-label="%[3]s" font-family="%[4]s">`+
		"\n<title>%[3]s. %[5]s</title>\n<defs>", n(width), height, escape(c.title), sans, escape(c.about)) +
		stripes("sometimes", "#3a2c0c", "2.4", refit) + stripes("boot", "#2b2b2b", "1.6", "#3f4349") + point("arrow", soft) + point("arrow-white", white) +
		fmt.Sprintf("</defs>\n<rect width=\"%s\" height=\"%s\" rx=\"12\" fill=\"%s\"/>\n", n(width), height, back) + strings.Join(c.parts, "\n") + "\n</svg>\n"
}
