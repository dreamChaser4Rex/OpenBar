package main

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
	"candle/market"
)

type tpoBand struct {
	Show       bool    `json:"show"`
	Multiplier float64 `json:"multiplier"`
}

const tpoMaxSpacing = 24

type tpoSettings struct {
	Version int `json:"version"`

	ShowTPO, ShowIB, ExtendIB, ShowSP, ExtendSP, ExtendPOC bool
	ShowVWAP, ShowDPOC, ShowDVA, ShowLabels                bool
	ShowMainChart                                          bool

	Period, Block string
	Rows, Ticks   int
	ValueArea     float64
	WidthPct      float64
	MinSP         int

	IBText, VAHText, VALText, SPText, POCText                     string
	TagMode, DateFormat                                           string
	LabelColor, ProfileColor, POCColor, VAColor, SinglePrintColor hexColor
	BlockColor, BlockVAColor                                      hexColor

	IBMode, IBSession, IBTimezone string
	IBBlocks                      int
	IBFill, IBBorder              hexColor
	DPOCColor, DVAColor           hexColor

	HideVWAPOnDWM bool
	VWAPAnchor    string
	VWAPSource    string
	VWAPOffset    int
	VWAPBandMode  string
	VWAPBands     [3]tpoBand
}

func defaultTPOSettings() tpoSettings {
	return tpoSettings{
		Version: 4,
		ShowTPO: true, ShowIB: true, ExtendIB: true, ShowSP: true, ShowMainChart: true,
		ExtendSP: true, ExtendPOC: true, ShowLabels: true,
		Period: "1d", Block: "30m", Rows: 50, ValueArea: 70, WidthPct: 100, MinSP: 2,
		IBText: "初始平衡", VAHText: "价值区间高", VALText: "价值区间低", SPText: "单印", POCText: "裸 POC",
		TagMode: "Prefix", DateFormat: "dd MMM",
		POCColor: hexColor(mygostyle.Hex("#d6336c")), VAColor: hexColor(mygostyle.Hex("#3b4cb8").Alpha(0.8)),
		SinglePrintColor: hexColor(mygostyle.Hex("#7e3fd1").Alpha(0.55)),
		IBMode:           "blocks", IBBlocks: 2, IBSession: "0930-1030", IBTimezone: "Exchange",
		IBFill: hexColor(mygostyle.Hex("#f59f00").Alpha(0.12)), IBBorder: hexColor(mygostyle.Hex("#f59f00").Alpha(0)),
		DPOCColor: hexColor(mygostyle.Hex("#f76707")), DVAColor: hexColor(mygostyle.Hex("#0c8599")),
		VWAPAnchor: "Session", VWAPSource: "hlc3", VWAPBandMode: "deviation",
		VWAPBands: [3]tpoBand{{Multiplier: 1}, {Multiplier: 2}, {Multiplier: 3}},
	}
}

func (s *tpoSettings) fix() {
	if s.Version == 0 {
		*s = defaultTPOSettings()
	}
	d := defaultTPOSettings()
	if s.Version < 2 {
		s.ShowMainChart = true
	}
	if s.Version < 4 && s.WidthPct <= 80 {
		s.WidthPct = d.WidthPct
	}
	s.Version = 4
	if _, ok := market.ParseInterval(s.Period); !ok {
		s.Period = d.Period
	}
	if _, ok := market.ParseInterval(s.Block); !ok {
		s.Block = d.Block
	}
	s.Rows = min(max(s.Rows, 10), 500)
	s.Ticks = min(max(s.Ticks, 0), 1_000_000)
	if !finite(s.ValueArea) || s.ValueArea < 1 || s.ValueArea > 100 {
		s.ValueArea = d.ValueArea
	}
	if !finite(s.WidthPct) || s.WidthPct < 5 || s.WidthPct > 100 {
		s.WidthPct = d.WidthPct
	}
	s.MinSP = min(max(s.MinSP, 1), 500)
	s.IBBlocks = min(max(s.IBBlocks, 1), 500)
	switch s.TagMode {
	case "Prefix", "Date":
	default:
		s.TagMode = d.TagMode
	}
	switch s.IBMode {
	case "blocks", "custom":
	default:
		s.IBMode = d.IBMode
	}
	if !validTPOIBSession(s.IBSession) {
		s.IBSession = d.IBSession
	}
	if s.IBTimezone != "Exchange" {
		if _, err := time.LoadLocation(s.IBTimezone); err != nil {
			s.IBTimezone = d.IBTimezone
		}
	}
	switch s.VWAPAnchor {
	case "Session", "Week", "Month", "Quarter", "Year", "Decade", "Century", "Earnings", "Dividends", "Splits":
	default:
		s.VWAPAnchor = d.VWAPAnchor
	}
	switch s.VWAPSource {
	case "open", "high", "low", "close", "hl2", "hlc3", "ohlc4":
	default:
		s.VWAPSource = d.VWAPSource
	}
	if s.VWAPOffset < -500 || s.VWAPOffset > 500 {
		s.VWAPOffset = 0
	}
	if s.VWAPBandMode != "deviation" && s.VWAPBandMode != "percentage" {
		s.VWAPBandMode = d.VWAPBandMode
	}
	for i := range s.VWAPBands {
		if !finite(s.VWAPBands[i].Multiplier) || s.VWAPBands[i].Multiplier < 0 || s.VWAPBands[i].Multiplier > 100 {
			s.VWAPBands[i].Multiplier = d.VWAPBands[i].Multiplier
		}
	}
	if s.DateFormat == "" {
		s.DateFormat = d.DateFormat
	}
}

func validTPOIBSession(s string) bool {
	if len(s) != 9 || s[4] != '-' {
		return false
	}
	for _, part := range []string{s[:4], s[5:]} {
		hour, _ := strconv.Atoi(part[:2])
		minute, _ := strconv.Atoi(part[2:])
		if hour > 23 || minute > 59 {
			return false
		}
		for _, c := range part {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	return true
}

type tpoBlock struct {
	first, last int
	hi, lo      float64
	key         int64
	letter      string
}

type tpoRow struct {
	hits  []bool
	count int
}

func tpoRowLetters(row tpoRow, blocks []tpoBlock) string {
	var letters strings.Builder
	for i, hit := range row.hits {
		if hit && i < len(blocks) {
			letters.WriteString(blocks[i].letter)
		}
	}
	return letters.String()
}

func tpoProfileModeFlags(mode string) (blocks, letters bool) {
	switch mode {
	case "blocks":
		return true, false
	case "letters":
		return false, true
	case "both":
		return true, true
	default:
		return false, false
	}
}

func tpoProfileModeName(blocks, letters bool) string {
	switch {
	case blocks && letters:
		return "both"
	case blocks:
		return "blocks"
	case letters:
		return "letters"
	default:
		return ""
	}
}

func tpoProfileModeWithFeature(mode, feature string, expanded bool) string {
	blocks, letters := tpoProfileModeFlags(mode)
	switch feature {
	case "blocks":
		blocks = expanded
	case "letters":
		letters = expanded
	}
	return tpoProfileModeName(blocks, letters)
}

func tpoCellSquare(x, y, side float32) ui.Rect {
	return ui.Rect{X: x - side/2, Y: y - side/2, W: side, H: side}
}

func tpoCollapsedBox(x, y, width, height float32) ui.Rect {
	return ui.Rect{X: x - width/2, Y: y - height/2, W: width, H: height}
}

func tpoGridGeometry(regionWidth float32, blockCount int, barWidth, rowHeight, px float32) (side, gap, pitch float32) {
	if blockCount <= 0 || regionWidth <= 0 {
		return max(px, 1), max(px*0.5, 0.5), 0
	}
	pitch = regionWidth / float32(blockCount)
	pitch = max(pitch, px)
	side = pitch * 0.76
	side = min(side, max(barWidth*0.76, px))
	side = min(side, max(rowHeight*0.76, px))
	gap = (pitch - side) / 2
	gap = min(gap, side*0.25)
	gap = max(gap, px*0.5)
	return min(side, pitch-px), gap, pitch
}

func tpoCollapsedGrid(regionWidth float32, count int, barWidth, rowSpan, px float32) (side, pitch float32) {
	if count <= 0 || regionWidth <= 0 {
		return max(px, 1), max(px*2, 2)
	}
	available := regionWidth / float32(count)
	side = max(available*0.76, px)
	pitch = available
	return side, pitch
}

func tpoCollapsedBlockColumns(regionWidth float32, blockCount int) (side, pitch float32) {
	if blockCount <= 0 || regionWidth <= 0 {
		return max(regionWidth, 1), regionWidth
	}
	pitch = regionWidth / float32(blockCount)
	side = pitch * 0.76
	return max(side, 1), pitch
}

func tpoCollapsedRowLayout(regionWidth float32, blockCount int, rowHeight, px float32) (side, gap, pitch float32) {
	if blockCount <= 0 || regionWidth <= 0 {
		return max(px, 1), max(px*0.5, 0.5), 0
	}
	pitch = regionWidth / float32(blockCount)
	pitch = max(pitch, px)
	side = pitch * 0.76
	side = min(side, max(rowHeight*0.76, px))
	gap = (pitch - side) / 2
	gap = min(gap, side*0.25)
	gap = max(gap, px*0.5)
	return min(side, pitch-px), gap, pitch
}

func tpoVerticalSubcount(rowHeight, side, gap float32) int {
	pitch := side + gap*2
	if rowHeight <= pitch {
		return 1
	}
	return max(1, int(math.Ceil(float64(rowHeight/pitch))))
}

func tpoCollapsedSubcount(rowHeight, side, gap float32) int {
	return tpoVerticalSubcount(rowHeight, side, gap)
}

func tpoBlockCenter(profileStart, profileEnd int, block tpoBlock, regionX, regionWidth float32) float32 {
	span := float32(profileEnd - profileStart + 1)
	if span <= 0 || regionWidth <= 0 {
		return regionX + regionWidth/2
	}
	centerBar := (float32(block.first) + float32(block.last)) / 2
	progress := (centerBar - float32(profileStart)) / span
	progress = min(max(progress, 0), 1)
	return regionX + progress*regionWidth
}

type tpoProfileRegion struct {
	x, width float32
}

func tpoProfileBounds(periodStart, periodEnd, widthPct float32) (x, width float32) {
	periodWidth := max(periodEnd-periodStart, 0)
	if periodWidth <= 0 {
		return periodStart, 0
	}
	pct := min(max(widthPct/100, 0.05), 1)
	width = periodWidth * pct
	x = periodStart
	return x, width
}

func tpoCollapsedProfileBounds(profileStart, profileEnd float32) (x, width float32) {
	width = max(profileEnd-profileStart, 0)
	return profileStart, width
}

func tpoCollapsedPeriodEnd(profileStart, profileWidth float32) float32 {
	if profileWidth <= 0 {
		return profileStart
	}
	return profileStart + profileWidth
}

func tpoProfileRegions(x, width float32, blocksExpanded, lettersExpanded bool) (collapsed, expanded tpoProfileRegion, split bool) {
	collapsed = tpoProfileRegion{x: x, width: width}
	expanded = collapsed
	if blocksExpanded == lettersExpanded {
		return collapsed, expanded, false
	}
	collapsed.width = width * 0.35
	expanded.x += collapsed.width
	expanded.width -= collapsed.width
	return collapsed, expanded, true
}

func tpoProfileWidthPct(configured float32, blocksExpanded, lettersExpanded bool) float32 {
	if !blocksExpanded && !lettersExpanded {
		return 100
	}
	return configured
}

type tpoProfile struct {
	first, last int
	key         int64
	blocks      []tpoBlock
	base, step  float64
	rows        []tpoRow
	poc, vah    int
	val         int
}

type tpoDeveloping struct {
	poc, vah, val float64
}

func tpoLetter(i int) string {
	switch {
	case i < 26:
		return string(rune('A' + i))
	case i < 52:
		return string(rune('a' + i - 26))
	case i < 62:
		return string(rune('0' + i - 52))
	default:
		return string(rune('Α' + (i-62)%24))
	}
}

func buildTPOProfiles(bars []market.Bar, period, block string, ivMs int64, dayOf func(int64) int64, loc *time.Location, tick float64, rowsAuto, ticks int, vaPct float64) []tpoProfile {
	if len(bars) == 0 {
		return nil
	}
	if loc == nil {
		loc = time.UTC
	}
	if dayOf == nil {
		dayOf = midnights(time.UTC)
	}
	if tick <= 0 || !finite(tick) {
		tick = 1
	}
	out := make([]tpoProfile, 0, len(bars)/20+1)
	for i, b := range bars {
		pk := tpoPeriodStart(b.T, period, dayOf, loc)
		if len(out) == 0 || out[len(out)-1].key != pk {
			out = append(out, tpoProfile{first: i, last: i, key: pk})
		}
		p := &out[len(out)-1]
		p.last = i
		bk := tpoPeriodStart(b.T, block, dayOf, loc)
		if bi, ok := market.ParseInterval(block); ok && ivMs >= int64(bi.N)*unitMillis(bi.Unit) {
			bk = b.T
		}
		if len(p.blocks) == 0 || p.blocks[len(p.blocks)-1].key != bk {
			p.blocks = append(p.blocks, tpoBlock{first: i, last: i, hi: b.H, lo: b.L, key: bk, letter: tpoLetter(len(p.blocks))})
		} else {
			bk := &p.blocks[len(p.blocks)-1]
			bk.last, bk.hi, bk.lo = i, max(bk.hi, b.H), min(bk.lo, b.L)
		}
	}
	for i := range out {
		calcTPOProfile(&out[i], tick, rowsAuto, ticks, vaPct)
	}
	return out
}

func mergeTPOProfile(left, right tpoProfile, tick float64, rows, ticks int, vaPct float64) tpoProfile {
	merged := tpoProfile{
		first: left.first, last: right.last, key: left.key,
		blocks: append(slices.Clone(left.blocks), right.blocks...),
	}
	for i := range merged.blocks {
		merged.blocks[i].letter = tpoLetter(i)
	}
	calcTPOProfile(&merged, tick, rows, ticks, vaPct)
	return merged
}

func mergeTPOProfiles(profiles []tpoProfile, merges map[int64]int64, tick float64, rows, ticks int, vaPct float64) []tpoProfile {
	if len(merges) == 0 || len(profiles) < 2 {
		return profiles
	}
	out := make([]tpoProfile, 0, len(profiles))
	for i := 0; i < len(profiles); {
		p := profiles[i]
		j := i + 1
		for j < len(profiles) {
			parent, ok := merges[profiles[j].key]
			if !ok || parent != p.key {
				break
			}
			p = mergeTPOProfile(p, profiles[j], tick, rows, ticks, vaPct)
			j++
		}
		out = append(out, p)
		i = j
	}
	return out
}

func unitMillis(unit byte) int64 {
	switch unit {
	case 's':
		return 1_000
	case 'm':
		return 60_000
	case 'h':
		return 3_600_000
	case 'd':
		return dayMs
	case 'w':
		return 7 * dayMs
	case 'M':
		return 30 * dayMs
	}
	return 0
}

func tpoPeriodStart(ms int64, tf string, dayOf func(int64) int64, loc *time.Location) int64 {
	iv, ok := market.ParseInterval(tf)
	if !ok {
		return ms
	}
	at := time.UnixMilli(ms).In(loc)
	switch iv.Unit {
	case 's', 'm', 'h':
		start := dayOf(ms)
		width := int64(iv.N) * unitMillis(iv.Unit)
		return start + ((ms-start)/width)*width
	case 'd':
		if iv.N == 1 {
			return dayOf(ms)
		}
		days := calendarDayNumber(at)
		return calendarDateAt(floorDiv(days, int64(iv.N))*int64(iv.N), loc).UnixMilli()
	case 'w':
		days := calendarDayNumber(at)
		weekStart := days - int64((at.Weekday()+6)%7)
		base := calendarDayNumber(time.Date(1970, time.January, 5, 0, 0, 0, 0, loc))
		step := int64(iv.N) * 7
		return calendarDateAt(base+floorDiv(weekStart-base, step)*step, loc).UnixMilli()
	case 'M':
		month := int64(at.Year()*12 + int(at.Month()) - 1)
		base := floorDiv(month, int64(iv.N)) * int64(iv.N)
		return time.Date(int(base/12), time.Month(base%12+1), 1, 0, 0, 0, 0, loc).UnixMilli()
	}
	return ms
}

func calendarDayNumber(at time.Time) int64 {
	return time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, time.UTC).Unix() / 86_400
}

func calendarDateAt(day int64, loc *time.Location) time.Time {
	d := time.Unix(day*86_400, 0).UTC()
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc)
}

func floorDiv(n, d int64) int64 {
	q, r := n/d, n%d
	if r < 0 {
		q--
	}
	return q
}

func calcTPOProfile(p *tpoProfile, tick float64, rowsAuto, ticks int, vaPct float64) {
	hi, lo := p.blocks[0].hi, p.blocks[0].lo
	for _, b := range p.blocks[1:] {
		hi, lo = max(hi, b.hi), min(lo, b.lo)
	}
	rowsAuto = min(max(rowsAuto, 10), 500)
	step := tick
	if ticks > 0 {
		step = float64(ticks) * tick
	} else {
		step = max(tick, math.Round(((hi-lo)/float64(rowsAuto))/tick)*tick)
	}
	step = max(step, math.Ceil((hi-lo)/999/tick)*tick)
	if step <= 0 || !finite(step) {
		step = tick
	}
	base := math.Floor(lo/step) * step
	n := min(max(int(math.Floor((hi-base)/step+1e-6))+1, 1), 999)
	p.base, p.step = base, step
	p.rows = make([]tpoRow, n)
	for i := range p.rows {
		p.rows[i].hits = make([]bool, len(p.blocks))
	}
	for bi, b := range p.blocks {
		i1 := max(0, int(math.Floor((b.lo-base)/step+1e-6)))
		i2 := min(n-1, int(math.Floor((b.hi-base)/step+1e-6)))
		for row := i1; row <= i2; row++ {
			p.rows[row].hits[bi] = true
			p.rows[row].count++
		}
	}
	counts := make([]int, len(p.rows))
	for i := range p.rows {
		counts[i] = p.rows[i].count
	}
	p.poc, p.vah, p.val = tpoValueArea(counts, vaPct)
}

func tpoValueArea(counts []int, vaPct float64) (poc, vah, val int) {
	maxC, total := 0, 0
	for _, count := range counts {
		maxC, total = max(maxC, count), total+count
	}
	if maxC == 0 {
		return 0, 0, 0
	}
	best, mid := math.MaxFloat64, float64(len(counts)-1)/2
	for i, count := range counts {
		dist := math.Abs(float64(i) - mid)
		if count == maxC && dist < best {
			poc, best = i, dist
		}
	}
	vah, val = poc, poc
	target, acc := float64(total)*min(max(vaPct, 1), 100)/100, maxC
	for float64(acc) < target && (vah < len(counts)-1 || val > 0) {
		above, below := -1, -1
		if vah < len(counts)-1 {
			above = counts[vah+1]
		}
		if val > 0 {
			below = counts[val-1]
		}
		if above >= below {
			vah++
			acc += above
		} else {
			val--
			acc += below
		}
	}
	return poc, vah, val
}

func tpoDevelopingLevels(p tpoProfile, vaPct float64) []tpoDeveloping {
	counts := make([]int, len(p.rows))
	out := make([]tpoDeveloping, 0, len(p.blocks))
	for bi := range p.blocks {
		for ri := range p.rows {
			if p.rows[ri].hits[bi] {
				counts[ri]++
			}
		}
		poc, vah, val := tpoValueArea(counts, vaPct)
		out = append(out, tpoDeveloping{
			poc: p.base + (float64(poc)+0.5)*p.step,
			vah: p.base + float64(vah+1)*p.step,
			val: p.base + float64(val)*p.step,
		})
	}
	return out
}

func tpoSource(b market.Bar, source string) float64 {
	switch source {
	case "open":
		return b.O
	case "high":
		return b.H
	case "low":
		return b.L
	case "close":
		return b.C
	case "hl2":
		return (b.H + b.L) / 2
	case "ohlc4":
		return (b.O + b.H + b.L + b.C) / 4
	default:
		return (b.H + b.L + b.C) / 3
	}
}

type tpoVWAPPoint struct {
	value, sigma float64
	ok           bool
}

func tpoVWAP(bars []market.Bar, anchor, source string, dayOf func(int64) int64, loc *time.Location) ([]tpoVWAPPoint, bool) {
	out := make([]tpoVWAPPoint, len(bars))
	if anchor == "Earnings" || anchor == "Dividends" || anchor == "Splits" {
		return out, false
	}
	tf := map[string]string{"Session": "1d", "Week": "1w", "Month": "1M", "Quarter": "3M", "Year": "12M"}[anchor]
	if tf == "" && anchor != "Decade" && anchor != "Century" {
		return out, false
	}
	var key int64
	var sumV, sumPV, sumP2V float64
	for i, b := range bars {
		next := tpoAnchorStart(b.T, anchor, tf, dayOf, loc)
		if i == 0 || next != key {
			key, sumV, sumPV, sumP2V = next, 0, 0, 0
		}
		v := max(b.V, 0)
		price := tpoSource(b, source)
		sumV += v
		sumPV += price * v
		sumP2V += price * price * v
		if sumV > 0 {
			mean := sumPV / sumV
			out[i] = tpoVWAPPoint{value: mean, sigma: math.Sqrt(max(sumP2V/sumV-mean*mean, 0)), ok: true}
		}
	}
	return out, true
}

func tpoAnchorStart(ms int64, anchor, tf string, dayOf func(int64) int64, loc *time.Location) int64 {
	if anchor == "Decade" || anchor == "Century" {
		at := time.UnixMilli(ms).In(loc)
		span := 10
		if anchor == "Century" {
			span = 100
		}
		year := at.Year() / span * span
		return time.Date(year, time.January, 1, 0, 0, 0, 0, loc).UnixMilli()
	}
	return tpoPeriodStart(ms, tf, dayOf, loc)
}

func (a *application) drawTPO(p *ui.Painter, plot ui.Rect, k palette, bars []market.Bar, v view, from, to int, y func(float64) float32, px, barWidth float32) {
	cfg := &a.set.Chart.TPO
	loc, dayOf := a.set.Chart.loc(), a.dayOf()
	chartIV := intradayOf(a.interval)
	iv, ok := intervalOf(chartIV)
	ivMs := int64(0)
	if ok {
		ivMs = iv.ms
	}
	profiles := buildTPOProfiles(bars, cfg.Period, cfg.Block, ivMs, dayOf, loc, a.tick(a.symbol), cfg.Rows, cfg.Ticks, cfg.ValueArea)
	profiles = mergeTPOProfiles(profiles, a.cell.tpoProfileMerges, a.tick(a.symbol), cfg.Rows, cfg.Ticks, cfg.ValueArea)
	n := len(bars)
	xAt := func(i int) float32 { return plot.X + v.x(i, plot.W, n) }
	clipLeft, clipRight := plot.X, plot.X+plot.W
	profileInk := cfg.ProfileColor.or(k.text)
	vaInk := cfg.VAColor.or(mygostyle.Hex("#3b4cb8"))
	profileBlockInk := cfg.BlockColor.or(profileInk)
	vaBlockInk := cfg.BlockVAColor.or(vaInk)
	pocInk := cfg.POCColor.or(mygostyle.Hex("#d6336c"))
	spInk := cfg.SinglePrintColor.or(mygostyle.Hex("#7e3fd1").Alpha(0.55))
	labelInk := cfg.LabelColor.or(k.text)
	tag := func(pf *tpoProfile) string {
		if cfg.TagMode == "Date" {
			at := time.UnixMilli(bars[pf.first].T).In(loc)
			layout := cfg.DateFormat
			if iv, ok := market.ParseInterval(cfg.Period); ok && (iv.Unit == 's' || iv.Unit == 'm' || iv.Unit == 'h') {
				layout += " HH:mm"
			}
			return at.Format(tpoGoLayout(layout))
		}
		return tpoPrefix(cfg.Period)
	}

	for pi := range profiles {
		pf := &profiles[pi]
		x0, x1 := xAt(pf.first), xAt(pf.last+1)
		periodTag := tag(pf)
		if cfg.ShowTPO && x1 >= clipLeft && x0 <= clipRight {
			profileW := x1 - x0
			if profileW > 0 {
				mode := a.cell.tpoProfileModes[pf.key]
				blocksExpanded, lettersExpanded := tpoProfileModeFlags(mode)
				profilePct := tpoProfileWidthPct(float32(cfg.WidthPct), blocksExpanded, lettersExpanded)
				profileX, maxProfileW := tpoProfileBounds(x0, x1, profilePct)
				if !blocksExpanded && !lettersExpanded {
					profileW = maxProfileW
				}
				rowHeight := tpoAbs(y(pf.base+pf.step) - y(pf.base))
				collapsedRegion, expandedRegion, split := tpoProfileRegions(profileX, maxProfileW, blocksExpanded, lettersExpanded)
				drawCollapsedRow := func(row tpoRow, ri int, region tpoProfileRegion) {
					side, _, pitch := tpoCollapsedRowLayout(region.width, len(pf.blocks), rowHeight, px)
					rowSpan := tpoAbs(y(pf.base+float64(ri+1)*pf.step) - y(pf.base+float64(ri)*pf.step))
					subcount := tpoCollapsedSubcount(rowSpan, side, px)
					subpitch := rowSpan / float32(subcount)
					subside := min(side, subpitch*0.76)
					subside = max(subside, px)
					hitIndex := 0
					yc := y(pf.base + (float64(ri)+0.5)*pf.step)
					for bi, hit := range row.hits {
						if !hit {
							continue
						}
						x := region.x + (float32(hitIndex)+0.5)*pitch
						x = min(max(x, region.x+subside/2), region.x+region.width-subside/2)
						hitIndex++
						blockColor, letterColor := profileBlockInk, profileInk
						if ri >= pf.val && ri <= pf.vah {
							blockColor, letterColor = vaBlockInk, vaInk
						}
						if ri == pf.poc {
							blockColor, letterColor = pocInk, pocInk
						}
						for si := range subcount {
							ycSub := yc + (float32(si)-float32(subcount-1)/2)*subpitch
							box := tpoCellSquare(x, ycSub, subside)
							p.Fill(box, mygostyle.Color(blockColor).Alpha(0.35), 0)
							outline(p, box, max(px, 1), mygostyle.Color(blockColor))
							font := min(float32(11), subside*0.72)
							label(p, x, box.Y+box.H/2, span(pf.blocks[bi].letter, font, mygostyle.Color(letterColor), 500), alignCenter)
						}
					}
				}
				drawCells := func(row tpoRow, ri int, region tpoProfileRegion, drawBlocks, drawLetters, compact bool) {
					blockCount := len(pf.blocks)
					side, gap, pitch := tpoGridGeometry(region.width, blockCount, barWidth, rowHeight, px)
					rowSpan := tpoAbs(y(pf.base+float64(ri+1)*pf.step) - y(pf.base+float64(ri)*pf.step))
					subcount := tpoVerticalSubcount(rowSpan, side, gap)
					subpitch := rowSpan / float32(subcount)
					subside := min(side, subpitch*0.76)
					subside = max(subside, px)
					if compact {
						horizontalSide, collapsedPitch := tpoCollapsedBlockColumns(region.width, blockCount)
						pitch = collapsedPitch
						subcount = tpoCollapsedSubcount(rowSpan, horizontalSide, px)
						subpitch = rowSpan / float32(subcount)
						subside = horizontalSide
					}
					for bi, hit := range row.hits {
						if !hit {
							continue
						}
						column := bi
						x := region.x + (float32(column)+0.5)*pitch
						if compact {
							x = region.x + subside/2 + float32(column)*pitch
						}
						x = min(max(x, region.x+subside/2), region.x+region.width-subside/2)
						price := pf.base + (float64(ri)+0.5)*pf.step
						yc := y(price)
						blockColor, letterColor := profileBlockInk, profileInk
						if ri >= pf.val && ri <= pf.vah {
							blockColor, letterColor = vaBlockInk, vaInk
						}
						if ri == pf.poc {
							blockColor, letterColor = pocInk, pocInk
						}
						for si := range subcount {
							ycSub := yc + (float32(si)-float32(subcount-1)/2)*subpitch
							box := tpoCellSquare(x, ycSub, subside)
							if compact {
								boxHeight := min(rowSpan*0.76, subside)
								boxHeight = max(boxHeight, px)
								box = tpoCollapsedBox(x, ycSub, subside, boxHeight)
							}
							if drawBlocks && box.W > 0 {
								p.Fill(box, mygostyle.Color(blockColor).Alpha(0.35), 0)
								outline(p, box, max(px, 1), mygostyle.Color(blockColor))
							}
							if drawLetters {
								font := min(float32(11), subside*0.72)
								yText := ycSub
								if drawBlocks {
									yText = box.Y + box.H/2
								}
								label(p, x, yText, span(pf.blocks[bi].letter, font, mygostyle.Color(letterColor), 500), alignCenter)
							}
						}
					}
				}
				p.Clip(ui.Rect{X: x0, Y: plot.Y, W: profileW, H: plot.H}, 0, func() {
					for ri, row := range pf.rows {
						if row.count == 0 {
							continue
						}
						price := pf.base + (float64(ri)+0.5)*pf.step
						yc := y(price)
						if yc < plot.Y-8 || yc > plot.Y+plot.H+8 {
							continue
						}
						switch {
						case split && blocksExpanded:
							drawCollapsedRow(row, ri, collapsedRegion)
							drawCells(row, ri, expandedRegion, true, false, false)
						case split && lettersExpanded:
							drawCollapsedRow(row, ri, collapsedRegion)
							drawCells(row, ri, expandedRegion, false, true, false)
						case !blocksExpanded && !lettersExpanded:
							drawCollapsedRow(row, ri, collapsedRegion)
						default:
							drawCells(row, ri, collapsedRegion, true, true, false)
						}
					}
				})
			}
		}

		pocY := y(pf.base + (float64(pf.poc)+0.5)*pf.step)
		vahY := y(pf.base + float64(pf.vah+1)*pf.step)
		valY := y(pf.base + float64(pf.val)*pf.step)
		end := pf.last
		touched := false
		if cfg.ExtendPOC && pi < len(profiles)-1 {
			end = n - 1
			for i := pf.last + 1; i < n; i++ {
				if bars[i].H >= pf.base+(float64(pf.poc)+0.5)*pf.step && bars[i].L <= pf.base+(float64(pf.poc)+0.5)*pf.step {
					end, touched = i, true
					break
				}
			}
		}
		xEnd := xAt(end + 1)
		if cfg.ShowTPO && xEnd >= clipLeft && x0 <= clipRight {
			p.Line(x0, pocY, xEnd, pocY, px, pocInk)
			p.Line(x0, vahY, xAt(pf.last+1), vahY, px, vaInk)
			p.Line(x0, valY, xAt(pf.last+1), valY, px, vaInk)
			if cfg.ShowLabels {
				label(p, xAt(pf.last+1), vahY-8, span(periodTag+" "+lang.T(cfg.VAHText), 10, labelInk, 500), alignEnd)
				label(p, xAt(pf.last+1), valY+8, span(periodTag+" "+lang.T(cfg.VALText), 10, labelInk, 500), alignEnd)
				if pi < len(profiles)-1 && (!cfg.ExtendPOC || !touched) {
					label(p, xEnd, pocY-8, span(periodTag+" "+lang.T(cfg.POCText), 10, labelInk, 500), alignEnd)
				}
			}
		}

		if cfg.ShowTPO && cfg.ShowSP {
			for runStart := 1; runStart < len(pf.rows); {
				if pf.rows[runStart].count != 1 {
					runStart++
					continue
				}
				runEnd := runStart
				for runEnd < len(pf.rows) && pf.rows[runEnd].count == 1 {
					runEnd++
				}
				if runEnd-runStart < cfg.MinSP || runEnd >= len(pf.rows) {
					runStart = runEnd
					continue
				}
				top := y(pf.base + float64(runEnd)*pf.step)
				bottom := y(pf.base + float64(runStart)*pf.step)
				right := xAt(pf.last + 1)
				if cfg.ExtendSP && pi < len(profiles)-1 {
					for i := pf.last + 1; i < n; i++ {
						right = xAt(i + 1)
						if bars[i].H >= pf.base+float64(runStart)*pf.step && bars[i].L <= pf.base+float64(runEnd)*pf.step {
							break
						}
					}
				}
				r := ui.Rect{X: x0, Y: min(top, bottom), W: max(right-x0, px), H: max(tpoAbs(bottom-top), px)}
				p.Fill(r, spInk, 0)
				if cfg.ShowLabels {
					label(p, right, (top+bottom)/2, span(periodTag+" "+lang.T(cfg.SPText), 9, labelInk, 400), alignEnd)
				}
				runStart = runEnd
			}
		}

		if cfg.ShowIB && ivMs > 0 && ivMs < dayMs {
			ibLoc := loc
			if in, ok := daySession(a.symbol); ok && in.Loc != nil {
				ibLoc = in.Loc
			}
			ibHi, ibLo, ibEnd, found := tpoInitialBalance(bars, pf, cfg, ibLoc)
			if found {
				right := xAt(ibEnd + 1)
				if cfg.ExtendIB {
					right = xAt(pf.last + 1)
				}
				top, bottom := y(ibHi), y(ibLo)
				r := ui.Rect{X: x0, Y: min(top, bottom), W: max(right-x0, px), H: max(tpoAbs(bottom-top), px)}
				p.Fill(r, cfg.IBFill.or(mygostyle.Hex("#f59f00").Alpha(0.12)), 0)
				outline(p, r, px, cfg.IBBorder.or(mygostyle.Hex("#f59f00").Alpha(0)))
				if cfg.ShowLabels {
					label(p, right, (top+bottom)/2, span(periodTag+" "+lang.T(cfg.IBText), 10, labelInk, 500), alignEnd)
				}
			}
		}
	}

	if cfg.ShowDPOC || cfg.ShowDVA {
		if len(profiles) > 0 {
			pf := &profiles[len(profiles)-1]
			for i, level := range tpoDevelopingLevels(*pf, cfg.ValueArea) {
				b := pf.blocks[i]
				x0, x1 := xAt(b.first), xAt(b.last+1)
				if cfg.ShowDPOC {
					p.Line(x0, y(level.poc), x1, y(level.poc), max(1.5*px, px), cfg.DPOCColor.or(mygostyle.Hex("#f76707")))
				}
				if cfg.ShowDVA {
					p.Line(x0, y(level.vah), x1, y(level.vah), px, cfg.DVAColor.or(mygostyle.Hex("#0c8599")))
					p.Line(x0, y(level.val), x1, y(level.val), px, cfg.DVAColor.or(mygostyle.Hex("#0c8599")))
				}
			}
		}
	}

	if cfg.ShowVWAP && !(cfg.HideVWAPOnDWM && tpoDailyOrHigher(a.interval)) {
		points, supported := tpoVWAP(bars, cfg.VWAPAnchor, cfg.VWAPSource, dayOf, loc)
		if !supported {
			label(p, plot.X+8, plot.Y+14, span(lang.T("VWAP 的财报、分红和拆股锚点暂无行情数据"), 11, k.muted, 400), alignStart)
		} else {
			hasVolume := false
			for _, point := range points {
				hasVolume = hasVolume || point.ok
			}
			if hasVolume {
				a.drawTPOVWAP(p, plot, bars, v, from, to, y, px, points, cfg)
			} else {
				label(p, plot.X+8, plot.Y+14, span(lang.T("该品种没有成交量数据，无法计算 VWAP"), 11, k.muted, 400), alignStart)
			}
		}
	}
}

func (a *application) tpoProfiles() []tpoProfile {
	bars, _ := a.displayBars()
	if len(bars) == 0 {
		return nil
	}
	loc := a.set.Chart.loc()
	profiles := buildTPOProfiles(bars, a.set.Chart.TPO.Period, a.set.Chart.TPO.Block, a.intervalMs(),
		a.dayOf(), loc, a.tick(a.symbol), a.set.Chart.TPO.Rows, a.set.Chart.TPO.Ticks, a.set.Chart.TPO.ValueArea)
	return mergeTPOProfiles(profiles, a.cell.tpoProfileMerges, a.tick(a.symbol),
		a.set.Chart.TPO.Rows, a.set.Chart.TPO.Ticks, a.set.Chart.TPO.ValueArea)
}

func (a *application) tpoProfileAt(x float32) (int64, bool) {
	bars, _ := a.displayBars()
	if len(bars) == 0 || a.plotW <= 0 || x < 0 || x >= a.plotW {
		return 0, false
	}
	index := min(max(int(math.Floor(float64(a.view.index(x, a.plotW, len(bars))))), 0), len(bars)-1)
	for _, profile := range a.tpoProfiles() {
		if index >= profile.first && index <= profile.last {
			return profile.key, true
		}
	}
	return 0, false
}

func (a *application) toggleTPOProfileMode(key int64, feature string) {
	blocks, letters := tpoProfileModeFlags(a.cell.tpoProfileModes[key])
	switch feature {
	case "blocks":
		blocks = !blocks
	case "letters":
		letters = !letters
	case "both":
		blocks, letters = !(blocks && letters), !(blocks && letters)
	}
	mode := tpoProfileModeName(blocks, letters)
	if a.cell.tpoProfileModes == nil {
		a.cell.tpoProfileModes = make(map[int64]string)
	}
	if mode != "" {
		a.cell.tpoProfileModes[key] = mode
	} else {
		delete(a.cell.tpoProfileModes, key)
	}
	a.save()
}

func (a *application) resetTPOProfile(key int64) {
	delete(a.cell.tpoProfileModes, key)
	for child, parent := range a.cell.tpoProfileMerges {
		if child == key || parent == key {
			delete(a.cell.tpoProfileMerges, child)
		}
	}
	a.save()
}

func (a *application) mergeTPOProfileWith(key int64, direction int) {
	profiles := a.tpoProfiles()
	index := slices.IndexFunc(profiles, func(p tpoProfile) bool { return p.key == key })
	if index < 0 {
		return
	}
	left, right := index, index+1
	if a.tpoMergeSelecting && a.tpoMergeSelection != key {
		selected := slices.IndexFunc(profiles, func(p tpoProfile) bool { return p.key == a.tpoMergeSelection })
		if selected < 0 || max(selected-index, index-selected) != 1 {
			return
		}
		left, right = min(selected, index), max(selected, index)
	} else if direction < 0 {
		left, right = index-1, index
	}
	if left < 0 || right >= len(profiles) {
		return
	}
	parent := profiles[left].key
	if a.cell.tpoProfileMerges == nil {
		a.cell.tpoProfileMerges = make(map[int64]int64)
	}
	raw := a.rawTPOProfiles()
	for _, profile := range raw {
		if profile.first >= profiles[right].first && profile.last <= profiles[right].last && profile.key != parent {
			a.cell.tpoProfileMerges[profile.key] = parent
		}
	}
	a.tpoMergeSelecting, a.tpoMergeSelection = false, 0
	a.save()
}

func (a *application) rawTPOProfiles() []tpoProfile {
	bars, _ := a.displayBars()
	if len(bars) == 0 {
		return nil
	}
	return buildTPOProfiles(bars, a.set.Chart.TPO.Period, a.set.Chart.TPO.Block, a.intervalMs(),
		a.dayOf(), a.set.Chart.loc(), a.tick(a.symbol), a.set.Chart.TPO.Rows, a.set.Chart.TPO.Ticks, a.set.Chart.TPO.ValueArea)
}

func (a *application) tpoContextMenu(m *ui.Menu, key int64) {
	owner := a.cell
	a.tpoMenuCell, a.tpoMenuKey = owner, key
	m.Item(lang.T("图表设置…")).ID("tpo-chart-settings").OnClick(func() { a.openSettingsPage("图表") })
	m.Item(lang.T("TPO 流设置…")).ID("tpo-flow-settings").OnClick(func() { a.openSettingsPage("K线") })
	m.Separator()
	mode := owner.tpoProfileModes[key]
	blocksExpanded, lettersExpanded := tpoProfileModeFlags(mode)
	for _, item := range []struct {
		label, mode string
	}{
		{"展开区块", "blocks"}, {"展开字母", "letters"}, {"展开区块和字母", "both"},
	} {
		checked := item.mode == "blocks" && blocksExpanded ||
			item.mode == "letters" && lettersExpanded ||
			item.mode == "both" && blocksExpanded && lettersExpanded
		m.Item(lang.T(item.label)).ID("tpo-expand-" + item.mode).Checked(checked).OnClick(func() {
			a.on(owner, func() { a.toggleTPOProfileMode(key, item.mode) })
		})
	}
	m.Separator()
	profiles := a.tpoProfiles()
	index := slices.IndexFunc(profiles, func(p tpoProfile) bool { return p.key == key })
	m.Item(lang.T("向右合并 TPO")).ID("tpo-merge-right").Disabled(index < 0 || index+1 >= len(profiles) && !a.tpoMergeSelecting).OnClick(func() {
		a.on(owner, func() { a.mergeTPOProfileWith(key, 1) })
	})
	m.Item(lang.T("向左合并 TPO")).ID("tpo-merge-left").Disabled(index <= 0 && !a.tpoMergeSelecting).OnClick(func() {
		a.on(owner, func() { a.mergeTPOProfileWith(key, -1) })
	})
	m.Item(lang.T("开始合并选择")).ID("tpo-merge-select").OnClick(func() {
		a.tpoMergeSelection, a.tpoMergeSelecting = key, true
		a.notify(lang.T("右键相邻 TPO 并选择合并"), "")
	})
	m.Item(lang.T("取消合并选择")).ID("tpo-merge-cancel").Disabled(!a.tpoMergeSelecting).OnClick(func() {
		a.tpoMergeSelecting, a.tpoMergeSelection = false, 0
	})
	m.Item(lang.T("重置此 TPO")).ID("tpo-reset-one").OnClick(func() { a.on(owner, func() { a.resetTPOProfile(key) }) })
	m.Separator()
	m.Item(lang.T("展开所有区块")).ID("tpo-expand-all-blocks").OnClick(func() {
		a.on(owner, func() {
			profiles := a.rawTPOProfiles()
			if len(profiles) > 0 && a.cell.tpoProfileModes == nil {
				a.cell.tpoProfileModes = make(map[int64]string)
			}
			for _, profile := range profiles {
				mode := tpoProfileModeWithFeature(a.cell.tpoProfileModes[profile.key], "blocks", true)
				if mode != "" {
					a.cell.tpoProfileModes[profile.key] = mode
				}
			}
			a.save()
		})
	})
	m.Item(lang.T("展开所有字母")).ID("tpo-expand-all-letters").OnClick(func() {
		a.on(owner, func() {
			profiles := a.rawTPOProfiles()
			if len(profiles) > 0 && owner.tpoProfileModes == nil {
				owner.tpoProfileModes = make(map[int64]string)
			}
			for _, profile := range profiles {
				mode := tpoProfileModeWithFeature(owner.tpoProfileModes[profile.key], "letters", true)
				if mode != "" {
					owner.tpoProfileModes[profile.key] = mode
				}
			}
			a.save()
		})
	})
	m.Item(lang.T("重置所有 TPO")).ID("tpo-reset-all").OnClick(func() {
		a.on(owner, func() {
			owner.tpoProfileModes, owner.tpoProfileMerges = nil, nil
			a.tpoMergeSelecting, a.tpoMergeSelection = false, 0
			a.save()
		})
	})
	st := &a.set.Chart
	m.Submenu(lang.T("显示"), func(m *ui.Menu) {
		cfg := &st.TPO
		toggle := func(label, id string, checked bool, set func()) {
			m.Item(lang.T(label)).ID(id).Checked(checked).OnClick(func() {
				a.on(owner, func() { set(); a.save() })
			})
		}
		toggle("显示主图", "tpo-show-main", cfg.ShowMainChart, func() { cfg.ShowMainChart = !cfg.ShowMainChart })
		toggle("简短数字", "tpo-short-numbers", st.ShortNumbers, func() { st.ShortNumbers = !st.ShortNumbers })
		toggle("TPO 交易时段标记", "tpo-session-markers", st.Breaks, func() { st.Breaks = !st.Breaks })
		toggle("显示最新价格", "tpo-last-price", st.LastPrice != "none", func() {
			if st.LastPrice == "none" {
				st.LastPrice = ""
			} else {
				st.LastPrice = "none"
			}
		})
		toggle("显示 X 网格", "tpo-grid-x", st.VertGrid, func() { st.VertGrid = !st.VertGrid })
		toggle("显示 Y 网格", "tpo-grid-y", st.HorzGrid, func() { st.HorzGrid = !st.HorzGrid })
		toggle("显示十字光标", "tpo-crosshair", !st.HideCrosshair, func() { st.HideCrosshair = !st.HideCrosshair })
		toggle("显示鼠标坐标", "tpo-mouse-coordinates", st.MouseCoordinates, func() { st.MouseCoordinates = !st.MouseCoordinates })
		toggle("显示水印", "tpo-watermark", st.Watermark, func() { st.Watermark = !st.Watermark })
		toggle("显示计时器", "tpo-timer", st.Countdown, func() { st.Countdown = !st.Countdown })
		toggle("显示工具栏", "tpo-tools", a.set.DrawTools, func() { a.set.DrawTools = !a.set.DrawTools })
		toggle("显示内存用量", "tpo-memory", st.MemoryUsage, func() { st.MemoryUsage = !st.MemoryUsage })
		toggle("显示 FPS", "tpo-fps", st.FPSCounter, func() { st.FPSCounter = !st.FPSCounter })
	})
	m.Submenu(lang.T("数据"), func(m *ui.Menu) {
		now := a.chartTime().In(st.loc())
		for _, scope := range []struct{ key, label string }{
			{"day", lang.F("重新下载本日数据 %s", now.Format("2006-01-02"))},
			{"week", lang.F("重新下载本周数据 %s", now.AddDate(0, 0, -int((now.Weekday()+6)%7)).Format("2006-01-02"))},
			{"month", lang.F("重新下载本月数据 %s", now.Format("2006-01"))},
			{"all", lang.T("重新下载所有数据")},
		} {
			scopeKey, label := scope.key, scope.label
			m.Item(label).ID("tpo-data-" + scopeKey).OnClick(func() { a.reloadTPOData(owner, scopeKey) })
		}
		m.Item(lang.T("删除缓存并重新加载")).ID("tpo-data-clear").OnClick(func() { a.reloadTPOData(owner, "reload") })
	})
	m.Separator()
	m.Item(lang.T("重置图表比例")).ID("tpo-reset-scale").OnClick(func() {
		a.on(owner, func() {
			owner.scale = prices{}
			for _, pane := range owner.paneViews {
				pane.scale = prices{}
			}
			owner.repaintData()
		})
	})
	m.Item(lang.T("重新加载图表…")).ID("tpo-reload-chart").OnClick(func() {
		a.on(owner, func() { a.open(owner.symbol, owner.interval) })
	})
}

func (a *application) reloadTPOData(owner *cell, scope string) {
	sym, interval := owner.symbol, owner.interval
	source, kind, _ := a.klineProfile(sym)
	identity := klineCacheIdentity{Source: source, Market: kind, Symbol: sym}
	feed := a.barFeedFor(sym, interval)
	loc := a.set.Chart.loc()
	now := a.chartTime()
	start := tpoDataRangeStart(scope, now, loc, a.dayOf())
	ctx, cancel := context.WithCancel(context.Background())
	a.spawn(func() {
		err := a.klines.clear(identity)
		if err == nil {
			end := int64(0)
			for page := 0; page < 1000; page++ {
				if err = ctx.Err(); err != nil {
					break
				}
				got, fetchErr := feed.Klines(ctx, sym, interval, end, fullPageBars)
				if fetchErr != nil {
					err = fetchErr
					break
				}
				if len(got) == 0 || scope != "reload" && got[0].T <= start {
					break
				}
				next := got[0].T - 1
				if end > 0 && next >= end {
					err = errors.New(lang.T("历史数据下载没有进展"))
					break
				}
				end = next
				if scope == "reload" || len(got) < fullPageBars {
					break
				}
				if page == 999 && scope == "all" {
					err = errors.New(lang.T("历史数据下载超过 1000 页"))
				}
			}
		}
		a.post(func() {
			cancel()
			if err != nil {
				a.notify(lang.F("TPO 数据重新下载失败：%s", err.Error()), "")
				return
			}
			a.restartTPOFeed(owner)
		})
	})
}

func tpoDataRangeStart(scope string, now time.Time, loc *time.Location, dayOf func(int64) int64) int64 {
	switch scope {
	case "reload":
		return -1 << 63
	case "day":
		return dayOf(now.UnixMilli())
	case "week":
		at := now.In(loc)
		day := time.Date(at.Year(), at.Month(), at.Day(), 0, 0, 0, 0, loc)
		return day.AddDate(0, 0, -int((at.Weekday()+6)%7)).UnixMilli()
	case "month":
		at := now.In(loc)
		return time.Date(at.Year(), at.Month(), 1, 0, 0, 0, 0, loc).UnixMilli()
	default:
		return -1 << 63
	}
}

func (a *application) restartTPOFeed(owner *cell) {
	members := []*cell{owner}
	if feed := owner.share; feed != nil {
		members = slices.Clone(feed.cells)
		feed.stop()
		feed.cells = nil
		delete(a.feeds, feed.key)
		for _, member := range members {
			if member.share == feed {
				member.share, member.feedPage = nil, nil
			}
		}
	}
	for _, member := range members {
		a.on(member, func() { a.open(member.symbol, member.interval) })
	}
}

func tpoInitialBalance(bars []market.Bar, pf *tpoProfile, cfg *tpoSettings, loc *time.Location) (hi, lo float64, last int, ok bool) {
	last = pf.first
	if cfg.IBMode == "blocks" {
		count := min(cfg.IBBlocks, len(pf.blocks))
		if count == 0 {
			return 0, 0, last, false
		}
		hi, lo = pf.blocks[0].hi, pf.blocks[0].lo
		for _, b := range pf.blocks[:count] {
			hi, lo, last = max(hi, b.hi), min(lo, b.lo), b.last
		}
		return hi, lo, last, true
	}
	start, end, valid := parseTPOIBSession(cfg.IBSession)
	if !valid {
		return 0, 0, last, false
	}
	if cfg.IBTimezone != "Exchange" {
		if zone, err := time.LoadLocation(cfg.IBTimezone); err == nil {
			loc = zone
		}
	}
	found := false
	for i := pf.first; i <= pf.last; i++ {
		at := time.UnixMilli(bars[i].T).In(loc)
		minute := at.Hour()*60 + at.Minute()
		in := start <= end && minute >= start && minute < end || start > end && (minute >= start || minute < end)
		if in {
			if !found {
				hi, lo, found = bars[i].H, bars[i].L, true
			} else {
				hi, lo = max(hi, bars[i].H), min(lo, bars[i].L)
			}
			last = i
		}
	}
	return hi, lo, last, found
}

func parseTPOIBSession(s string) (int, int, bool) {
	if !validTPOIBSession(s) {
		return 0, 0, false
	}
	parse := func(s string) int {
		h, _ := time.Parse("1504", s)
		return h.Hour()*60 + h.Minute()
	}
	return parse(s[:4]), parse(s[5:]), true
}

func tpoDailyOrHigher(iv string) bool {
	m, ok := market.ParseInterval(iv)
	return ok && (m.Unit == 'd' || m.Unit == 'w' || m.Unit == 'M')
}

func tpoGoLayout(s string) string {
	replacer := strings.NewReplacer(
		"yyyy", "2006", "yy", "06", "MMM", "Jan", "MM", "01", "dd", "02",
		"HH", "15", "mm", "04", "ss", "05", "M", "1", "d", "2",
	)
	return replacer.Replace(s)
}

func tpoAbs(v float32) float32 {
	return float32(math.Abs(float64(v)))
}

func tpoPrefix(tf string) string {
	iv, ok := market.ParseInterval(tf)
	if !ok {
		return tf
	}
	unit := map[byte]string{'s': "s", 'm': "m", 'h': "H", 'd': "D", 'w': "W", 'M': "M"}[iv.Unit]
	return fmt.Sprintf("%d%s", iv.N, unit)
}

func (a *application) drawTPOVWAP(p *ui.Painter, plot ui.Rect, bars []market.Bar, v view, from, to int, y func(float64) float32, px float32, points []tpoVWAPPoint, cfg *tpoSettings) {
	n := len(bars)
	xAt := func(i int) float32 { return plot.X + v.x(i+cfg.VWAPOffset, plot.W, n) }
	bandColors := []mygostyle.Color{mygostyle.Hex("#089981"), mygostyle.Hex("#808000"), mygostyle.Hex("#008080")}
	for i := max(from, 0); i <= min(to, n-1); i++ {
		prev := i - 1
		if prev < 0 || !points[i].ok || !points[prev].ok {
			continue
		}
		for bi, band := range cfg.VWAPBands {
			if !band.Show {
				continue
			}
			dist := points[i].sigma
			if cfg.VWAPBandMode == "percentage" {
				dist = points[i].value / 100
			}
			d := dist * band.Multiplier
			color := bandColors[bi].Alpha(0.05)
			top0, bot0 := y(points[prev].value+d), y(points[prev].value-d)
			top1, bot1 := y(points[i].value+d), y(points[i].value-d)
			r := ui.Rect{X: xAt(prev), Y: min(top0, top1), W: max(xAt(i)-xAt(prev), px), H: max(max(bot0, bot1)-min(top0, top1), px)}
			p.Fill(r, color, 0)
		}
	}
	line := func(value func(tpoVWAPPoint) float64, color mygostyle.Color, width float32) {
		for i := max(from, 0); i <= min(to, n-1); i++ {
			if !points[i].ok || i == 0 || !points[i-1].ok {
				continue
			}
			p.Line(xAt(i-1), y(value(points[i-1])), xAt(i), y(value(points[i])), width, color)
		}
	}
	line(func(p tpoVWAPPoint) float64 { return p.value }, mygostyle.Hex("#2962ff"), max(1.5*px, px))
	for i, band := range cfg.VWAPBands {
		if !band.Show {
			continue
		}
		color := bandColors[i]
		dist := func(p tpoVWAPPoint) float64 {
			if cfg.VWAPBandMode == "percentage" {
				return p.value / 100 * band.Multiplier
			}
			return p.sigma * band.Multiplier
		}
		for _, sign := range []float64{-1, 1} {
			line(func(p tpoVWAPPoint) float64 { return p.value + sign*dist(p) }, color, px)
		}
	}
}
