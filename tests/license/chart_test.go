// Package license_test checks the segments of the licenses: which frequencies turn amber, and where the dashed lines are.
package license_test

import (
	"slices"

	. "github.com/dechristopher/g90-refit/internal/bench"
	"github.com/dechristopher/g90-refit/internal/emu"
)

// The charts here are written out by license, as printed ones are. The firmware has two tables for each country, the bands of each license and what is
// sent where in them, and looks a signal up in both.

// segment is from and to, in kHz, and chart is some of them.
type (
	segment [2]float64
	chart   []segment
)

// has says whether a signal from low to high, in Hz, fits into one of them.
func (c chart) has(low, high int) bool {
	return slices.ContainsFunc(c, func(s segment) bool { return s[0]*1000 <= float64(low) && float64(high) <= s[1]*1000 })
}

// ends are all of them in Hz.
func (c chart) ends() (out []int) {
	for _, s := range c {
		out = append(out, int(s[0]*1000), int(s[1]*1000))
	}
	return out
}

func sorted(hz []int) []int { slices.Sort(hz); return slices.Compact(hz) }

// What is sent, as the plans have it.
type kind int

const (
	voice kind = iota
	data
	morse
	broadcast // AM
	repeaters // FM
)

// by mode
var (
	kinds  = [8]kind{LSB: voice, USB: voice, LData: data, UData: data, CW: morse, CWR: morse, AM: broadcast, FM: repeaters}
	signal = [8][2]int{LSB: {-2800, 0}, LData: {-2800, 0}, USB: {0, 2800}, UData: {0, 2800}, CW: {-75, 75}, CWR: {-75, 75}, AM: {-3000, 3000}, FM: {-5500, 5500}}
)

// ---- the USA ----

const (
	off = iota
	technician
	general
	advanced
	extra
)

var (
	usaCW = map[int]chart{
		extra: {{1800, 2000}, {3500, 4000}, {7000, 7300}, {10100, 10150}, {14000, 14350}, {18068, 18168}, {21000, 21450}, {24890, 24990}, {28000, 29700}},
		advanced: {{1800, 2000}, {3525, 3600}, {3700, 4000}, {7025, 7300}, {10100, 10150}, {14025, 14150}, {14175, 14350}, {18068, 18168}, {21025, 21200},
			{21225, 21450}, {24890, 24990}, {28000, 29700}},
		general: {{1800, 2000}, {3525, 3600}, {3800, 4000}, {7025, 7125}, {7175, 7300}, {10100, 10150}, {14025, 14150}, {14225, 14350}, {18068, 18168},
			{21025, 21200}, {21275, 21450}, {24890, 24990}, {28000, 29700}},
		technician: {{3525, 3600}, {7025, 7125}, {21025, 21200}, {28000, 28500}},
	}
	usaData = map[int]chart{
		extra: {{1800, 2000}, {3500, 3600}, {7000, 7125}, {10100, 10150}, {14000, 14150}, {18068, 18110}, {21000, 21200}, {24890, 24930}, {28000, 28300}},
		advanced: {{1800, 2000}, {3525, 3600}, {7025, 7125}, {10100, 10150}, {14025, 14150}, {18068, 18110}, {21025, 21200}, {24890, 24930},
			{28000, 28300}},
		general: {{1800, 2000}, {3525, 3600}, {7025, 7125}, {10100, 10150}, {14025, 14150}, {18068, 18110}, {21025, 21200}, {24890, 24930},
			{28000, 28300}},
		technician: {{28000, 28300}},
	}
	usaPhone = map[int]chart{
		extra:      {{1800, 2000}, {3600, 4000}, {7125, 7300}, {14150, 14350}, {18110, 18168}, {21200, 21450}, {24930, 24990}, {28300, 29700}},
		advanced:   {{1800, 2000}, {3700, 4000}, {7125, 7300}, {14175, 14350}, {18110, 18168}, {21225, 21450}, {24930, 24990}, {28300, 29700}},
		general:    {{1800, 2000}, {3800, 4000}, {7175, 7300}, {14225, 14350}, {18110, 18168}, {21275, 21450}, {24930, 24990}, {28300, 29700}},
		technician: {{28300, 28500}},
	}
	usaNames = map[int]string{technician: "Technician", general: "General", advanced: "Advanced", extra: "Extra"}
)

// inUSA is the chart for a license and a mode, without 60 m.
func inUSA(license, mode int) chart {
	switch kinds[mode] {
	case morse:
		return usaCW[license]
	case data:
		return usaData[license]
	case voice:
		return usaPhone[license]
	}
	if license == technician { // a Technician has only CW, data and SSB on HF
		return nil
	}
	return usaPhone[license]
}

// ---- other countries ----

const (
	usa = iota
	canada
	uk
	germany
	australia
	newZealand
	japan
	region1
	region2
	region3
)

type license struct {
	name  string
	bands chart
}

type country struct {
	name     string
	plan     int // the band plan of an IARU region, or 4: Japan's own
	licenses []license
}

func and(charts ...chart) chart { return slices.Concat(charts...) }

var (
	upper    = chart{{18068, 18168}, {21000, 21450}, {24890, 24990}, {28000, 29700}}
	hf1      = and(chart{{1810, 2000}, {3500, 3800}, {7000, 7200}, {10100, 10150}, {14000, 14350}}, upper)
	hf2      = and(chart{{1800, 2000}, {3500, 4000}, {7000, 7300}, {10100, 10150}, {14000, 14350}}, upper)
	hf3      = and(chart{{1800, 2000}, {3500, 3900}, {7000, 7200}, {10100, 10150}, {14000, 14350}}, upper)
	m60      = chart{{5351.5, 5366.5}}
	ofcom    = chart{{5258.5, 5264}, {5276, 5284}, {5288.5, 5292}, {5298, 5307}, {5313, 5323}, {5333, 5338}, {5354, 5358}, {5362, 5374.5}, {5378, 5382}, {5395, 5401.5}, {5403.5, 5406.5}}
	japanLow = chart{{1800, 1875}, {1907.5, 1912.5}, {3500, 3580}, {3599, 3612}, {3662, 3687}, {3702, 3716}, {3745, 3770}, {3791, 3805}, {7000, 7200}}
	japan15  = chart{{21000, 21450}, {24890, 24990}, {28000, 29700}}
	japan17  = chart{{18068, 18168}}
	law      = map[int]country{
		canada: {"Canada", 2, []license{{"Basic", nil}, {"Honours", hf2}, {"Advanced", hf2}}},
		uk:     {"UK", 1, []license{{"Foundation", hf1}, {"Intermed.", hf1}, {"Full", and(hf1, ofcom)}}},
		germany: {"Germany", 1, []license{{"Class N", chart{{28000, 29700}}}, {"Class E", chart{{1810, 2000}, {3500, 3800}, {21000, 21450}, {28000, 29700}}},
			{"Class A", and(hf1, m60)}}},
		australia: {"Australia", 3, []license{{"Foundation", chart{{3500, 3700}, {7000, 7300}, {21000, 21450}, {28000, 29700}}},
			{"Standard", chart{{3500, 3700}, {7000, 7300}, {14000, 14350}, {21000, 21450}, {28000, 29700}}},
			{"Advanced", and(chart{{1800, 1875}, {3500, 3700}, {3776, 3800}, {7000, 7300}, {10100, 10150}, {14000, 14350}}, upper)}}},
		newZealand: {"New Zealand", 3, []license{{"New", chart{{1800, 1950}, {3500, 3900}, {28000, 29700}}},
			{"General", and(chart{{1800, 1950}, {3500, 3900}}, m60, chart{{7000, 7300}, {10100, 10150}, {14000, 14350}}, upper)}}},
		japan: {"Japan", 4, []license{{"4th class", and(japanLow, japan15)}, {"3rd class", and(japanLow, japan17, japan15)},
			{"1st or 2nd", and(japanLow, chart{{10100, 10150}, {14000, 14350}}, japan17, japan15)}}},
		region1: {"IARU Reg. 1", 1, []license{{"Full", and(hf1, m60)}}},
		region2: {"IARU Reg. 2", 2, []license{{"Full", and(hf2, m60)}}},
		region3: {"IARU Reg. 3", 3, []license{{"Full", and(hf3, m60)}}},
	}
)

// Of the band plans: where data and SSB begin in each band, up to its end. 0: not there at all. AM and FM have places of their own in some.
var (
	bandEnds  = [9]float64{2000, 4000, 7300, 10150, 14350, 18168, 21450, 24990, 29700}
	dataFrom  = map[int][9]float64{1: {1838, 3570, 7040, 10130, 14070, 18095, 21070, 24915, 28070}, 2: {1839, 3570, 7040, 10130, 14070, 18095, 21070, 24915, 28070}, 3: {1830, 3535, 7030, 10130, 14070, 18095, 21070, 24915, 28070}, 4: {1830, 3530, 7030, 10120, 14070, 18080, 21070, 24900, 28070}}
	voiceFrom = map[int][9]float64{1: {1840, 3600, 7050, 0, 14101, 18111, 21151, 24931, 28225}, 2: {1840, 3600, 7050, 0, 14101, 18111, 21151, 24931, 28225}, 3: {1840, 3535, 7030, 0, 14100, 18110, 21150, 24930, 28225}, 4: {1845, 3530, 7030, 0, 14100, 18110, 21150, 24930, 28200}}
	amIn2     = chart{{1850, 2000}, {3600, 3625}, {3875, 3900}, {7100, 7300}, {14285, 14300}, {21380, 21450}, {29000, 29300}}
	fmIn      = map[int]chart{1: {{29000, 29700}}, 2: {{29000, 29300}, {29510, 29700}}, 3: {{29100, 29300}, {29510, 29700}}, 4: {{29000, 29300}, {29510, 29700}}}
)

func planned(plan int, k kind) chart {
	if k == repeaters {
		return fmIn[plan]
	}
	if k == broadcast && plan == 2 {
		return amIn2
	}
	begins := voiceFrom[plan]
	if k == data {
		begins = dataFrom[plan]
	}
	var out chart
	for n, from := range begins {
		if from != 0 {
			out = append(out, segment{from, bandEnds[n]})
		}
	}
	if plan == 4 { // on 160 m Japan has data up to 1912.5, and voices up to 1875
		out[0][1] = 1875
		if k == data {
			out[0][1] = 1912.5
		}
	}
	if plan == 2 && k == data {
		out = append(out, segment{1800, 1810})
	}
	return out
}

func on60m(hz int) bool { return hz > 5_250_000 && hz < 5_450_000 }

// fits says whether the law and the plan of a country have room for a signal.
func fits(where int, l license, mode, hz int) bool {
	c, k := law[where], kinds[mode]
	low, high := hz+signal[mode][0], hz+signal[mode][1]
	if !l.bands.has(low, high) || where == japan && l.name == "4th class" && k == morse {
		return false
	}
	if on60m(hz) {
		return k == morse || k == data || k == voice || k == broadcast && where == uk
	}
	return k == morse || planned(c.plan, k).has(low, high)
}

// abroad chooses a country and one of its licenses, by number.
func abroad(h *emu.Head, where, license int) {
	h.PutByte(CountryAt, Chosen|where, Chosen|where)
	h.PutByte(More, license<<2)
}
