package bench

import "github.com/dechristopher/g90-refit/internal/emu"

// ClearScreen is stock's routine for it.
const ClearScreen = 0x0801720C

// Ambers are those in which text is written. Turned round like the others they would be brown, and small letters look black.
var Ambers = []uint16{0x05FF, 0x4DDE, 0x45DE}

// BurntOrange is what Daylight has instead of them.
const BurntOrange = 25 | 18<<5

// ByDay is what patches/daylight-head has to make of a color.
func ByDay(color uint16) uint16 {
	c := int(color)
	for _, amber := range Ambers {
		if color == amber {
			return BurntOrange
		}
	}
	red, green, blue := c&31<<1|c&31>>4, c>>5&63, c>>11<<1|c>>15
	most := max(red, green)
	most += max(blue-most, 0) / 4
	light := 63 - most - min(red, green, blue)
	rest := 256 - (most-min(red, green, blue))*15/8
	return uint16((red+light)*rest/512 | (green+light)*rest/256<<5 | min(blue+light, 63)*rest/512<<11)
}

// SetDay switches Daylight on or off. The screen is empty then.
func SetDay(h *emu.Head, on bool) {
	h.T.Helper()
	h.PutByte(Newer, b2i(on))
	h.Call("use_daylight")
	h.Call(ClearScreen)
}
