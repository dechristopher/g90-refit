package docs

import (
	"fmt"
	"slices"
	"strings"

	"github.com/dechristopher/g90-refit/internal/firmware"
)

// pictures are the files in docs/images, without .svg.
var pictures map[string]func(d *Docs) *card

func init() {
	pictures = map[string]func(d *Docs) *card{"map-head-flash": headFlash, "map-head-ram": headRAM, "map-main-flash": mainFlash, "map-main-ram": mainRAM,
		"two-units": twoUnits, "one-patch": onePatch}
}

// Pictures are the files that go into docs/images, by name.
func (d *Docs) Pictures() map[string]string {
	out := map[string]string{}
	for name, draw := range pictures {
		out[name+".svg"] = draw(d).svg()
	}
	return out
}

func sizeText(n int) string {
	switch kb := float64(n) / 1024; {
	case n < 1024:
		return fmt.Sprintf("%d bytes", n)
	case n >= 10240 || n%1024 == 0:
		return fmt.Sprintf("%.0f KB", kb)
	default:
		return fmt.Sprintf("%.1f KB", kb)
	}
}

// scale returns the function from an address to its x, if these two are at the edges of the card.
func scale(start, end int) func(int) float64 {
	return func(address int) float64 { return edge + float64(address-start)*(width-2*edge)/float64(end-start) }
}

// bar is all of a memory, to scale. names: what is written into the block that begins at this address, if that is not its owner.
func (c *card) bar(regions []Region, names map[int]string) func(int) float64 {
	const height = 40
	x, last := scale(regions[0].Start, regions[len(regions)-1].End), -100.0
	for _, r := range regions {
		left, w, k := x(r.Start), x(r.End)-x(r.Start), r.kind()
		c.block(left, c.y, w, height, k, 2)
		name, ok := names[r.Start]
		if !ok {
			name = r.name()
		}
		size, ink, inset := sizeText(r.size()), looks[k].ink, 5.0
		if w > 60 {
			inset = 8
		}
		if w > widthOf(name, 12.5)+2*inset && k != ofSometimes {
			c.text(left+inset, c.y+17, name, style{size: 12.5, fill: ink, bold: true})
			if w > widthOf(size, 11)+2*inset {
				c.text(left+inset, c.y+32, size, style{size: 11, fill: ink})
			}
		}
		if left-last > 78 && left < width-edge-72 {
			c.address(left, c.y+height+15, r.Start)
			last = left
		}
	}
	c.y += height + 24
	return x
}

// magnifier goes from a part of the last bar to the full width below it.
func (c *card) magnifier(x func(int) float64, start, end int, height float64) {
	top, low := n(c.y-24), n(c.y+height)
	c.add(`<path d="M%s %sL%s %sH%sL%s %sz" fill="%s" fill-opacity=".05"/>`, f(x(start)), top, n(edge), low, n(width-edge), f(x(end)), top, white)
	c.y += height
}

// pages are those of a flash, side by side, each to scale and with words below it.
func (c *card) pages(regions []Region, start, page int, names ...string) {
	w := (width - 2*edge) / float64((regions[len(regions)-1].End-start)/page)
	for _, r := range regions {
		for at := max(r.Start, start); at < r.End; {
			number, until := (at-start)/page, min(r.End, start+((at-start)/page+1)*page)
			left := edge + float64(number)*w + float64((at-start)%page)*(w-8)/float64(page)
			c.block(left, c.y, float64(until-at)*(w-8)/float64(page), 34, r.kind(), 1)
			at = until
		}
	}
	most := 0
	for i, name := range names {
		c.address(edge+float64(i)*w, c.y+50, start+i*page)
		lines := strings.Split(name, "\n")
		for j, line := range lines {
			c.text(edge+float64(i)*w, c.y+68+15*float64(j), line, style{size: 11.5})
		}
		most = max(most, len(lines))
	}
	c.y += 68 + 15*float64(most) + 8
}

// grid is every byte of a small part, 32 in a row, as in a hex dump. What is too narrow for its name has a number, which is explained below.
func (c *card) grid(regions []Region, start, end int, title string) {
	const row, high, left = 32, 27, edge + 86
	c.heading(title)
	cell, first := (width-edge-left)/row, start-start%row
	y := func(at int) float64 { return c.y + float64((at-first)/row)*(high+3) }
	rows := (end - first + row - 1) / row
	for i := range rows {
		c.address(edge, y(first+i*row)+17, first+i*row)
	}
	var notes []string
	for _, r := range regions {
		var from, to int // the longest piece of it in one row
		for at, last := max(r.Start, first), min(r.End, first+rows*row); at < last; {
			until := min(last, at-at%row+row)
			c.block(left+float64((at-first)%row)*cell, y(at), float64(until-at)*cell, high, r.kind(), 2)
			if until-at > to-from {
				from, to = at, until
			}
			at = until
		}
		if to == 0 || r.free() || r.Is("Xiegu") || r.kind() == ofSometimes {
			continue
		}
		name := strings.TrimSuffix(strings.TrimSuffix(r.name(), "-head"), "-main")
		if widthOf(name, 11)+4 > float64(to-from)*cell {
			notes = append(notes, fmt.Sprintf("%d %s", len(notes)+1, name))
			name = fmt.Sprint(len(notes))
		}
		middle := left + (float64((from-first)%row)+float64(to-from)/2)*cell - 1
		c.text(middle, y(from)+18, name, style{size: 11, fill: looks[r.kind()].ink, middle: true, bold: true})
	}
	c.y += float64(rows)*(high+3) + 14
	if notes != nil {
		c.text(left, c.y, strings.Join(notes, "   ·   "), style{size: 11.5})
		c.y += 14
	}
	c.y += 14
}

func (c *card) heading(title string) {
	c.text(edge, c.y+10, title, style{size: 13, fill: white, bold: true})
	c.y += 22
}

// labels are names above a bar, on as many levels as they need, each with a line to its region.
func (c *card) labels(x func(int) float64, regions []Region) {
	type label struct {
		name     string
		at, left float64
		level    int
	}
	var labels []label
	var ends []float64 // of each level
	for _, r := range regions {
		if r.free() {
			continue
		}
		name, at := strings.TrimSuffix(r.name(), "-main"), x(r.Start)
		left := min(at, width-edge-widthOf(name, 11.5))
		level := slices.IndexFunc(ends, func(end float64) bool { return left > end+10 })
		if level < 0 {
			level, ends = len(ends), append(ends, 0)
		}
		ends[level] = left + widthOf(name, 11.5)
		labels = append(labels, label{name, at + min(3, (x(r.End)-at)/2), left, level})
	}
	top := c.y + 14*float64(len(ends)) + 4
	for _, l := range labels {
		y := c.y + 14*float64(l.level)
		c.add(`<path d="M%s %sV%s" fill="none" stroke="#565b63" stroke-width="1"/>`, f(l.at), n(top+4), f(y+3))
		c.box(l.left-2, y-8, widthOf(l.name, 11.5)+6, 13, back, 0, "")
		c.text(l.left, y+2, l.name, style{size: 11.5})
	}
	c.y = top + 6
}

// ---- the four maps ----

func headFlash(d *Docs) *card {
	regions := d.Regions(firmware.Head, "flash")
	c := newCard("Head unit: 256 KB of flash", "Flashing erases everything from 0x08004000 up to 0x0803e000. The four pages after that stay.")
	x := c.bar(regions, map[int]string{0x08000000: "boot", 0x08004000: "Xiegu's firmware V1.81", 0x0803C800: "", 0x0803D800: ""})
	c.magnifier(x, 0x0803C800, 0x08040000, 30)
	c.pages(regions, 0x0803C800, 0x800, "not used", "not used", "callsign\n(erased when\nyou flash)", "settings, and\nours behind\nthem",
		"menu words,\nand our log", "CW messages,\ncopy of the\ncallsign", "memory\nchannels")
	c.legend()
	return c
}

func headRAM(d *Docs) *card {
	regions := d.Regions(firmware.Head, "ram")
	c := newCard("Head unit: 48 KB of RAM",
		"The patches keep small variables in two places. The striped part is in use only while a picture moves, or while the SWR sweep is open.")
	x := c.bar(regions, map[int]string{0x20000000: "Xiegu's variables"})
	c.magnifier(x, 0x20008854, 0x20008968, 26)
	c.y += 12
	c.grid(regions, 0x20008840, 0x20008968, "Cleared when the radio starts")
	c.grid(regions, 0x200097C0, 0x200098C0, "Not cleared, so each patch sets its own before it reads it")
	c.legend()
	return c
}

func mainFlash(d *Docs) *card {
	c := newCard("Main unit: 1 MB of flash",
		"The upper half is empty in the stock firmware. Calibration and the memory of the antenna tuner are in a separate EEPROM.")
	c.bar(d.Regions(firmware.Main, "flash"), map[int]string{0x08000000: "", 0x08004000: "Xiegu's V1.81", 0x08080000: "voice 1", 0x080A0000: "voice 2",
		0x080C0000: "voice 3", 0x080E0000: "voice 4"})
	c.y += 8
	c.legend()
	return c
}

func mainRAM(d *Docs) *card {
	const upper, end = 0x2002C500, 0x20030000
	regions := d.Regions(firmware.Main, "ram")
	between := func(start, end int) (out []Region) {
		for _, r := range regions {
			if r.Start >= start && r.Start < end {
				out = append(out, r)
			}
		}
		return out
	}
	c := newCard("Main unit: 192 KB of RAM, and 64 KB more", "Room for the large tables: the zoom, the decoder and the noise reduction.")
	x := c.bar(regions, map[int]string{0x20000000: "Xiegu's variables", 0x20014800: "noise", 0x20018000: "zoom", 0x20021000: "decoder"})
	c.magnifier(x, upper, end, 30)
	x = scale(upper, end)
	c.y += 12
	c.labels(x, between(upper, end))
	for _, r := range between(upper, end) {
		c.block(x(r.Start), c.y, x(r.End)-x(r.Start), 28, r.kind(), 2)
	}
	for _, address := range []int{upper, 0x2002D000, 0x2002E000, 0x2002F000} {
		c.address(x(address), c.y+43, address)
	}
	c.y += 70
	c.heading("In front of the heap, from 0x2000db30: 288 bytes that are cleared when the radio starts")
	c.bar(between(0x2000DB30, 0x2000DC50), map[int]string{0x2000DB30: "keyer", 0x2000DC08: "", 0x2000DC0C: "qsk", 0x2000DC18: "sidetone", 0x2000DC30: "stuck"})
	c.y += 14
	c.heading("RAM that only the processor can reach. Xiegu's firmware does not use it")
	c.block(edge, c.y, (width-2*edge)*64/192, 40, ofRefit, 2) // to the scale of the first bar
	c.text(edge+8, c.y+17, "voice", style{size: 12.5, fill: ink, bold: true})
	c.text(edge+8, c.y+32, "64 KB", style{size: 11, fill: ink})
	c.address(edge, c.y+55, 0x10000000)
	c.y += 76
	c.legend()
	return c
}

// ---- the two diagrams ----

// twoUnits has the processors, the cable between them, and what each one has to do in time.
func twoUnits(*Docs) *card {
	c := newCard("Two units, two firmware files", "They only have a serial line between them. Neither can see the memory of the other.")
	const w, right = 330.0, width - edge - 330
	y := c.y
	for _, unit := range []struct {
		x           float64
		name, about string
		jobs        [3][2]string
	}{
		{edge, "Head unit", "Cortex-M3 at 72 MHz · 48 KB of RAM · screen, knobs, keys", [3][2]string{
			{"Timer interrupt, 2,000 times a second", "knobs, the link, the backlight"},
			{"Main loop", "keys, menus, the picture: 30 ms every 85 ms"},
			{"Power-fail interrupt, below 2.9 V", "saves the settings, if the power lasts"}}},
		{right, "Main unit", "Cortex-M4F · 256 KB of RAM · the radio itself", [3][2]string{
			{"Audio interrupt, every 667 µs", "about 65 % of the time is used, up to 82 %"},
			{"Timer interrupt, every millisecond", "the link, the CW keyer"},
			{"Main loop", "tuning, receive or transmit, the antenna tuner"}}},
	} {
		c.box(unit.x, y, w, 212, raised, 8, border)
		c.text(unit.x+16, y+27, unit.name, style{size: 15, fill: white, bold: true})
		c.text(unit.x+16, y+46, unit.about, style{size: 11.5, fill: soft})
		for i, job := range unit.jobs {
			top := y + 62 + 48*float64(i)
			c.box(unit.x+16, top, 3, 34, refit, 1, "")
			c.text(unit.x+28, top+14, job[0], style{size: 12.5, fill: white, bold: true})
			c.text(unit.x+28, top+30, job[1], style{size: 11.5})
		}
	}
	const middle, a, b = width / 2, edge + w + 8, right - 8
	c.text(middle, y+62, "settings and keys", style{size: 12.5, fill: white, middle: true, bold: true})
	c.arrow(soft, "M%v %vH%v", a, y+74, b)
	c.text(middle, y+92, "96 bytes, every 28 ms", style{size: 11.5, middle: true})
	c.text(middle, y+136, "spectrum and state", style{size: 12.5, fill: white, middle: true, bold: true})
	c.arrow(soft, "M%v %vH%v", b, y+148, a)
	c.text(middle, y+166, "372 bytes, every 85 ms", style{size: 11.5, middle: true})
	c.y = y + 232
	return c
}

// onePatch is the question at the first start, as it is: a site in Xiegu's code, a call back into it, and a site in a function of ours.
func onePatch(*Docs) *card {
	c := newCard("How a patch gets into the firmware", "The code of all patches is behind Xiegu's. A site is a place where an instruction becomes a jump to it.")
	const h, stockAt, power, others, menu, end = 112.0, edge, 388.0, 612.0, 672.0, width - edge
	y := c.y + 26
	for _, b := range []struct {
		x, end float64
		kind   kind
		name   string
	}{{stockAt, power, ofXiegu, "Xiegu's firmware V1.81"}, {power, others, ofRefit, "power-head"}, {others, menu, ofRefit, "..."},
		{menu, end - 46, ofRefit, "menu-head"}, {end - 46, end, ofNobody, "free"}} {
		c.block(b.x, y, b.end-b.x, h, b.kind, 2)
		c.text(b.x+10, y+21, b.name, style{size: 12.5, fill: looks[b.kind].ink, bold: true})
	}
	code := func(x, y, w float64, text string) {
		c.box(x, y, w, 20, ink, 3, "")
		c.text(x+8, y+14, text, style{size: 11, fill: white, mono: true})
	}
	code(stockAt+14, y+36, 250, "0x08009414  bl main_loop_once")
	code(stockAt+14, y+76, 250, "0x0800d2b8  the main loop")
	code(power+14, y+36, 146, "main_loop_once()")
	code(power+14, y+76, 146, "started()")
	code(menu+14, y+36, 124, "first_start()")
	number := func(x, y float64, i int) {
		c.add(`<circle cx="%s" cy="%s" r="9" fill="%s"/>`, n(x), n(y), white)
		c.text(x, y+4, fmt.Sprint(i), style{size: 11.5, fill: ink, middle: true, bold: true})
	}
	c.arrow(white, "M%v %vV%vH%vV%v", stockAt+232, y+34, y-20, power+126, y+34)
	number(power-24, y-20, 1)
	c.arrow(white, "M%v %vH%vV%vH%v", power+12, y+50, power-40, y+86, stockAt+267)
	number(power-40, y+68, 2)
	c.arrow(white, "M%v %vV%vH%vV%v", power+87, y+98, y+h+20, menu+76, y+59)
	number((others+menu)/2, y+h+20, 3)
	c.y = y + h + 58
	for i, text := range []string{
		"A site in patch.toml: the call of the main loop now goes to power-head. The build tool first checks that the old bytes are there.",
		"power-head calls the main loop itself. AT(address) in direct.h gives a function of Xiegu's a name.",
		"started() does nothing in power-head. A site of menu-head, with the name instead of an address, makes it jump to first_start().",
	} {
		number(edge+9, c.y-4, i+1)
		c.text(edge+28, c.y, text, style{size: 12.5})
		c.y += 25
	}
	c.y -= 4
	return c
}
