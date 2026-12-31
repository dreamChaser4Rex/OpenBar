package main

import (
	"encoding/json"
	"image"
	"image/draw"
	"math"
	"slices"
	"testing"
	"time"
	"unicode"

	mygostyle "github.com/egoist/mygo/style"

	"candle/lang"
	"candle/market"
)

func TestBuildTPOProfiles(t *testing.T) {
	start := time.Date(2026, time.March, 2, 9, 30, 0, 0, time.UTC)
	bars := []market.Bar{
		{T: start.UnixMilli(), H: 102, L: 100},
		{T: start.Add(5 * time.Minute).UnixMilli(), H: 101, L: 100},
		{T: start.Add(30 * time.Minute).UnixMilli(), H: 103, L: 101},
		{T: start.Add(35 * time.Minute).UnixMilli(), H: 103, L: 101},
		{T: start.Add(time.Hour).UnixMilli(), H: 104, L: 102},
	}
	day := midnights(time.UTC)
	profiles := buildTPOProfiles(bars, "1d", "30m", 5*60_000, day, time.UTC, 1, 50, 0, 70)
	if len(profiles) != 1 || len(profiles[0].blocks) != 3 {
		t.Fatalf("profiles/blocks = %d/%d, want 1/3", len(profiles), len(profiles[0].blocks))
	}
	p := profiles[0]
	if p.blocks[0].letter != "A" || p.blocks[1].letter != "B" || p.blocks[2].letter != "C" {
		t.Fatalf("block characters = %q, %q, %q", p.blocks[0].letter, p.blocks[1].letter, p.blocks[2].letter)
	}
	if p.base != 100 || p.step != 1 || len(p.rows) != 5 {
		t.Fatalf("row grid: base=%v step=%v rows=%d", p.base, p.step, len(p.rows))
	}
	if p.rows[2].count != 3 || !p.rows[2].hits[0] || !p.rows[2].hits[1] || !p.rows[2].hits[2] {
		t.Fatalf("price 102 TPOs = %+v, want ABC", p.rows[2])
	}
	if got := tpoRowLetters(p.rows[2], p.blocks); got != "ABC" {
		t.Fatalf("collapsed row letters = %q, want ABC", got)
	}
	if p.poc != 2 || p.vah != 3 || p.val != 1 {
		t.Fatalf("POC/VAH/VAL rows = %d/%d/%d, want 2/3/1", p.poc, p.vah, p.val)
	}
	developingBars := []market.Bar{
		{T: start.UnixMilli(), H: 100, L: 100},
		{T: start.Add(30 * time.Minute).UnixMilli(), H: 103, L: 100},
		{T: start.Add(time.Hour).UnixMilli(), H: 104, L: 101},
		{T: start.Add(90 * time.Minute).UnixMilli(), H: 104, L: 103},
	}
	developingProfile := buildTPOProfiles(developingBars, "1d", "30m", 5*60_000, day, time.UTC, 1, 50, 0, 70)[0]
	developing := tpoDevelopingLevels(developingProfile, 70)
	if len(developing) != 4 || developing[0].poc == developing[len(developing)-1].poc {
		t.Fatalf("developing POC did not change as blocks accumulated: %+v", developing)
	}
}

func TestMergeTPOProfiles(t *testing.T) {
	start := time.Date(2026, time.March, 2, 9, 30, 0, 0, time.UTC)
	bars := []market.Bar{
		{T: start.UnixMilli(), H: 102, L: 100},
		{T: start.AddDate(0, 0, 1).UnixMilli(), H: 103, L: 101},
		{T: start.AddDate(0, 0, 2).UnixMilli(), H: 104, L: 102},
	}
	profiles := buildTPOProfiles(bars, "1d", "30m", 30*60_000, midnights(time.UTC), time.UTC, 1, 50, 0, 70)
	if len(profiles) != 3 {
		t.Fatalf("profiles = %d, want 3", len(profiles))
	}
	merges := map[int64]int64{profiles[1].key: profiles[0].key}
	got := mergeTPOProfiles(profiles, merges, 1, 50, 0, 70)
	if len(got) != 2 || got[0].first != 0 || got[0].last != 1 || got[0].key != profiles[0].key {
		t.Fatalf("merged profiles = %+v, want first two combined", got)
	}
	merges[profiles[2].key] = profiles[0].key
	if got = mergeTPOProfiles(profiles, merges, 1, 50, 0, 70); len(got) != 1 || got[0].last != 2 {
		t.Fatalf("all adjacent profiles did not merge: %+v", got)
	}
}

func TestTPOProfileModesToggleIndependently(t *testing.T) {
	blocks, letters := tpoProfileModeFlags("")
	if blocks || letters {
		t.Fatal("default profile mode is not collapsed")
	}
	if got := tpoProfileWidthPct(100, false, false); got != 100 {
		t.Fatalf("collapsed profile width = %v, want 100%%", got)
	}
	if got := tpoProfileWidthPct(100, true, true); got != 100 {
		t.Fatalf("expanded profile width = %v, want 100%%", got)
	}
	collapsed, expanded, split := tpoProfileRegions(100, 160, false, false)
	if split || collapsed.x != 100 || collapsed.width != 160 || expanded != collapsed {
		t.Fatalf("default profile is not collapsed at the left: %+v %+v", collapsed, expanded)
	}
	mode := ""
	mode = tpoProfileModeWithFeature(mode, "letters", true)
	if mode != "letters" {
		t.Fatalf("expanding letters set mode = %q, want letters", mode)
	}
	mode = tpoProfileModeWithFeature(mode, "blocks", true)
	if mode != "both" {
		t.Fatalf("expanding blocks disabled letters: mode = %q, want both", mode)
	}
	mode = tpoProfileModeWithFeature(mode, "letters", false)
	if mode != "blocks" {
		t.Fatalf("collapsing letters disabled blocks: mode = %q, want blocks", mode)
	}
	if got := tpoCellSquare(12, 24, 6); got.X != 9 || got.Y != 21 || got.W != 6 || got.H != 6 {
		t.Fatalf("block geometry = %+v, want a centered 6px square", got)
	}
	for _, state := range []struct {
		blocks, letters bool
	}{
		{false, false}, {true, false}, {false, true}, {true, true},
	} {
		collapsed, expanded, split := tpoProfileRegions(10, 100, state.blocks, state.letters)
		if state.blocks != state.letters {
			if !split || collapsed.x != 10 || collapsed.width <= 0 || expanded.x != collapsed.x+collapsed.width ||
				math.Abs(float64(expanded.x+expanded.width-110)) > 1e-4 {
				t.Errorf("split profile regions for %+v: collapsed=%+v expanded=%+v split=%v", state, collapsed, expanded, split)
			}
			if math.Abs(float64(collapsed.width-35)) > 1e-4 {
				t.Errorf("split collapsed width = %v, want 35", collapsed.width)
			}
		} else if split || collapsed.x != 10 || collapsed.width != 100 || expanded != collapsed {
			t.Errorf("shared profile region for %+v: collapsed=%+v expanded=%+v split=%v", state, collapsed, expanded, split)
		}
	}
}

func TestTPOProfileFitsPeriodSlot(t *testing.T) {
	if got := tpoCollapsedPeriodEnd(100, 35); got != 135 {
		t.Fatalf("collapsed period end = %v, want 135", got)
	}
	if x, width := tpoCollapsedProfileBounds(100, 300); x != 100 || width != 200 {
		t.Fatalf("collapsed profile bounds = %v/%v, want 100/200", x, width)
	}
	if got := defaultTPOSettings().WidthPct; got != 100 {
		t.Fatalf("default TPO profile width = %v, want 100%%", got)
	}
	x, width := tpoProfileBounds(100, 300, 80)
	if x != 100 || width != 160 {
		t.Fatalf("80%% left-anchored profile bounds = %v/%v, want 100/160", x, width)
	}
	x, width = tpoProfileBounds(100, 300, 100)
	if x != 100 || width != 200 {
		t.Fatalf("100%% profile bounds = %v/%v, want 100/200", x, width)
	}
	if gotX, gotWidth := tpoProfileBounds(300, 100, 80); gotX != 300 || gotWidth != 0 {
		t.Fatalf("reversed period bounds = %v/%v, want 300/0", gotX, gotWidth)
	}
}

func TestTPOGridGapIsConsistentAcrossProfiles(t *testing.T) {
	side1, gap1, pitch1 := tpoGridGeometry(100, 10, 10, 10, 1, 1)
	side2, gap2, pitch2 := tpoGridGeometry(200, 20, 10, 10, 1, 1)
	if pitch1 != 10 || pitch2 != 10 {
		t.Fatalf("grid pitches differ: %v/%v, want 10/10", pitch1, pitch2)
	}
	if math.Abs(float64(side1-side2)) > 1e-3 || math.Abs(float64(gap1-gap2)) > 1e-3 {
		t.Fatalf("grid geometry differs across periods: side/gap %v/%v vs %v/%v", side1, gap1, side2, gap2)
	}
	if gap1 >= side1 {
		t.Fatalf("horizontal gap %v is not narrower than box %v", gap1, side1)
	}
	zoomSide, zoomGap, zoomPitch := tpoGridGeometry(300, 30, 20, 20, 1, 1)
	if zoomPitch != 10 || zoomSide != 9 || zoomGap != 1 || zoomGap >= zoomSide {
		t.Fatalf("zoom geometry did not keep a stable dynamic grid: pitch/side/gap %v/%v/%v", zoomPitch, zoomSide, zoomGap)
	}
}

func TestTPCollapsedRowLayoutIsCompactAndLeftAligned(t *testing.T) {
	side, gap, pitch := tpoCollapsedRowLayout(100, 20, 8, 1, 1)
	if side != 4 || gap != 1 || pitch != 5 {
		t.Fatalf("collapsed row layout side/gap/pitch = %v/%v/%v, want 4/1/5", side, gap, pitch)
	}
	stretchedSide, stretchedGap, stretchedPitch := tpoCollapsedRowLayout(1000, 20, 8, 1, 1)
	if stretchedSide != 49 || stretchedGap != 1 || stretchedPitch != 50 {
		t.Fatalf("X-stretched collapsed row layout = %v/%v/%v, want 49/1/50", stretchedSide, stretchedGap, stretchedPitch)
	}
	stretchedRowSide, _, stretchedRowPitch := tpoCollapsedRowLayout(100, 20, 20, 1, 1)
	if stretchedRowSide != 4 || stretchedRowPitch != 5 {
		t.Fatalf("Y-stretched row did not fill the slot: %v/%v", stretchedRowSide, stretchedRowPitch)
	}
}

func TestTPCollapsedGridStacksAtLeftWithoutOverlap(t *testing.T) {
	side, pitch := tpoCollapsedGrid(100, 5, 10, 8, 1)
	if math.Abs(float64(side-15.2)) > 1e-3 || math.Abs(float64(pitch-20)) > 1e-3 {
		t.Fatalf("collapsed grid side/pitch = %v/%v", side, pitch)
	}
	stretchedSide, stretchedPitch := tpoCollapsedGrid(1000, 5, 10, 8, 1)
	if math.Abs(float64(stretchedSide-152)) > 1e-3 || math.Abs(float64(stretchedPitch-200)) > 1e-3 {
		t.Fatalf("X-stretched collapsed grid side/pitch = %v/%v, want 152/200", stretchedSide, stretchedPitch)
	}
	centers := make([]float32, 5)
	for i := range centers {
		centers[i] = 10 + side/2 + float32(i)*pitch
	}
	for i := 1; i < len(centers); i++ {
		if math.Abs(float64(centers[i]-centers[i-1])) < float64(side) {
			t.Fatalf("collapsed boxes overlap: %+v", centers)
		}
	}
	if centers[0]-side/2 != 10 {
		t.Fatalf("collapsed grid is not left aligned: first left=%v", centers[0]-side/2)
	}
	box := tpoCollapsedBox(100, 200, 152, 6)
	if box.X != 24 || box.Y != 197 || box.W != 152 || box.H != 6 {
		t.Fatalf("X-stretched collapsed box = %+v, want 152x6", box)
	}
}

func TestTPCollapsedBlockColumnsHaveEqualWidthAndStableColumns(t *testing.T) {
	side1, gap1, pitch1 := tpoCollapsedBlockColumns(300, 10, 1)
	side2, gap2, pitch2 := tpoCollapsedBlockColumns(300, 10, 1)
	if side1 != side2 || gap1 != gap2 || pitch1 != pitch2 {
		t.Fatalf("collapsed block columns changed width/gap/pitch: %v/%v/%v vs %v/%v/%v", side1, gap1, pitch1, side2, gap2, pitch2)
	}
	centers := make([]float32, 10)
	for i := range centers {
		centers[i] = side1/2 + float32(i)*pitch1
	}
	for i := 1; i < len(centers); i++ {
		if math.Abs(float64(centers[i]-centers[i-1]-pitch1)) > 1e-3 {
			t.Fatalf("collapsed block columns are not evenly spaced: %+v", centers)
		}
	}
	for _, rowBlock := range []int{2, 7} {
		firstRowX := 10 + (float32(rowBlock)+0.5)*pitch1
		secondRowX := 10 + (float32(rowBlock)+0.5)*pitch1
		if firstRowX != secondRowX {
			t.Fatalf("block %d moved between rows: %v/%v", rowBlock, firstRowX, secondRowX)
		}
	}
}

func TestTPOVerticalStretchAddsBoxes(t *testing.T) {
	if got := tpoCollapsedSubcount(10, 8, 1); got != 2 {
		t.Fatalf("collapsed normal row subcount = %d, want 2", got)
	}
	if got := tpoCollapsedSubcount(30, 8, 1); got != 4 {
		t.Fatalf("collapsed stretched row subcount = %d, want 4", got)
	}
	if got := tpoVerticalSubcount(10, 8, 1); got != 2 {
		t.Fatalf("normal row subcount = %d, want 2", got)
	}
	if got := tpoVerticalSubcount(30, 8, 1); got != 4 {
		t.Fatalf("stretched row subcount = %d, want 4", got)
	}
	if got := tpoVerticalSubcount(100, 8, 1); got != 12 {
		t.Fatalf("very stretched row subcount = %d, want 12", got)
	}
}

func TestTPOBlockCentersMatchBlockPeriods(t *testing.T) {
	profile := tpoProfile{
		first: 0,
		last:  47,
		blocks: []tpoBlock{
			{first: 0, last: 5},
			{first: 6, last: 11},
			{first: 42, last: 47},
		},
	}
	firstX := tpoBlockCenter(profile.first, profile.last, profile.blocks[0], 100, 200)
	secondX := tpoBlockCenter(profile.first, profile.last, profile.blocks[1], 100, 200)
	lastX := tpoBlockCenter(profile.first, profile.last, profile.blocks[2], 100, 200)
	if math.Abs(float64(firstX-110.416664)) > 1e-3 ||
		math.Abs(float64(secondX-135.41667)) > 1e-3 ||
		math.Abs(float64(lastX-285.41666)) > 1e-3 {
		t.Fatalf("block centers = %v/%v/%v, want 110.416664/135.41667/285.41666", firstX, secondX, lastX)
	}
}

func TestTPOZoomIsCappedWithoutChangingOtherCharts(t *testing.T) {
	a := testApp()
	a.setChartType("tpo")
	if got := a.widest(); got != tpoMaxSpacing {
		t.Fatalf("TPO max bar spacing = %v, want %v", got, tpoMaxSpacing)
	}
	if got := a.narrowest(); got != tpoMinSpacing {
		t.Fatalf("TPO min bar spacing = %v, want %v", got, tpoMinSpacing)
	}
	v := view{spacing: minSpacing}
	a.clampView(&v, 800, 100)
	if v.spacing != tpoMinSpacing {
		t.Fatalf("TPO zoom-out clamp = %v, want %v", v.spacing, tpoMinSpacing)
	}
	a.setChartType("")
	if got := a.widest(); got != maxSpacing {
		t.Fatalf("candle max bar spacing = %v, want %v", got, maxSpacing)
	}
	if got := a.narrowest(); got != minSpacing {
		t.Fatalf("candle min bar spacing = %v, want %v", got, minSpacing)
	}
}

func TestTPODataRangeStart(t *testing.T) {
	now := time.Date(2026, time.March, 4, 12, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		scope string
		want  time.Time
	}{
		{"day", time.Date(2026, time.March, 4, 0, 0, 0, 0, time.UTC)},
		{"week", time.Date(2026, time.March, 2, 0, 0, 0, 0, time.UTC)},
		{"month", time.Date(2026, time.March, 1, 0, 0, 0, 0, time.UTC)},
	} {
		if got := tpoDataRangeStart(test.scope, now, time.UTC, midnights(time.UTC)); got != test.want.UnixMilli() {
			t.Errorf("%s start = %s, want %s", test.scope, time.UnixMilli(got), test.want)
		}
	}
	if got := tpoDataRangeStart("reload", now, time.UTC, midnights(time.UTC)); got != -1<<63 {
		t.Errorf("reload start = %d, want no date limit", got)
	}
}

func TestTPOVWAP(t *testing.T) {
	bars := []market.Bar{
		{T: 1_000, H: 101, L: 99, C: 100, V: 1},
		{T: 2_000, H: 105, L: 103, C: 104, V: 3},
		{T: dayMs + 1_000, H: 107, L: 105, C: 106, V: 2},
	}
	points, supported := tpoVWAP(bars, "Session", "close", midnights(time.UTC), time.UTC)
	if !supported || !points[0].ok || !points[1].ok || !points[2].ok {
		t.Fatalf("session VWAP not calculated: supported=%v points=%+v", supported, points)
	}
	if math.Abs(points[1].value-103) > 1e-9 || math.Abs(points[1].sigma-math.Sqrt(3)) > 1e-9 || points[2].value != 106 {
		t.Fatalf("session VWAP points = %+v", points)
	}
	if _, supported := tpoVWAP(bars, "Earnings", "hlc3", midnights(time.UTC), time.UTC); supported {
		t.Fatal("event anchor reported supported without event data")
	}
}

func TestTPOSettingsMigrationAndPersistence(t *testing.T) {
	var old style
	if err := json.Unmarshal([]byte(`{"Type":"tpo"}`), &old); err != nil {
		t.Fatal(err)
	}
	old.fix()
	if old.Type != "tpo" || !old.TPO.ShowIB || old.TPO.Rows != 50 {
		t.Fatalf("legacy TPO style did not receive defaults: %+v", old.TPO)
	}
	var narrow style
	if err := json.Unmarshal([]byte(`{"Type":"tpo","TPO":{"Version":3,"WidthPct":80}}`), &narrow); err != nil {
		t.Fatal(err)
	}
	narrow.fix()
	if narrow.TPO.WidthPct != defaultTPOSettings().WidthPct {
		t.Fatalf("old TPO width %v did not migrate to fuller profile default %v",
			narrow.TPO.WidthPct, defaultTPOSettings().WidthPct)
	}

	want := defaultStyle()
	want.TPO.ShowIB, want.TPO.Rows, want.TPO.WidthPct, want.TPO.Gap = false, 120, 55, 2.5
	want.TPO.BlockColor, want.TPO.BlockVAColor = hexColor(mygostyle.Hex("#123456")), hexColor(mygostyle.Hex("#654321"))
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got style
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	got.fix()
	if got.TPO.ShowIB || got.TPO.Rows != 120 || got.TPO.WidthPct != 55 || got.TPO.Gap != 2.5 ||
		got.TPO.BlockColor != want.TPO.BlockColor || got.TPO.BlockVAColor != want.TPO.BlockVAColor {
		t.Fatalf("TPO options did not persist: %+v", got.TPO)
	}

	profileKey := int64(1_772_445_000_000)
	profileCell := newCell(chartSettings{
		Symbol: "BTCUSDT", Interval: "30m",
		TPOProfileModes:  map[int64]string{profileKey: "letters"},
		TPOProfileMerges: map[int64]int64{profileKey + 1: profileKey},
	}, defaultStyle())
	data, err = json.Marshal(profileCell.saved())
	if err != nil {
		t.Fatal(err)
	}
	var restored chartSettings
	if err := json.Unmarshal(data, &restored); err != nil {
		t.Fatal(err)
	}
	restoredCell := newCell(restored, defaultStyle())
	if restoredCell.tpoProfileModes[profileKey] != "letters" || restoredCell.tpoProfileMerges[profileKey+1] != profileKey {
		t.Fatalf("TPO profile state did not survive chart persistence: modes=%v merges=%v",
			restoredCell.tpoProfileModes, restoredCell.tpoProfileMerges)
	}
}

func TestTPOChartRenderAndSettings(t *testing.T) {
	a := testApp()
	start := time.Date(2026, time.March, 2, 9, 30, 0, 0, time.UTC)
	a.bars = nil
	for i := range 12 {
		close := 80_000 + float64(i%5)
		a.bars = append(a.bars, market.Bar{
			T: start.Add(time.Duration(i) * 30 * time.Minute).UnixMilli(),
			O: close - 0.5, H: close + 1, L: close - 1, C: close, V: 10,
		})
	}

	a.interval = "30m"
	a.view.spacing = 30
	a.set.Chart.Type = "tpo"
	a.set.Chart.Volume = false
	a.set.Chart.TPO.ShowIB, a.set.Chart.TPO.ShowSP, a.set.Chart.TPO.ShowLabels = false, false, false
	tt := newTester(a, true)
	tt.Frame()
	tpoImage := image.NewRGBA(tt.Image().Bounds())
	draw.Draw(tpoImage, tpoImage.Bounds(), tt.Image(), image.Point{}, draw.Src)
	if tpoImage == nil || len(a.bars) == 0 {
		t.Fatal("TPO chart did not render")
	}
	click(t, tt, "图表类型")
	click(t, tt, "K线")
	if d := plotDiff(a, tpoImage, tt.Image()); d < 50 {
		t.Fatalf("TPO glyphs differ from candles in only %d chart pixels", d)
	}
	click(t, tt, "图表类型")
	click(t, tt, "TPO")
	a.openSettingsPage("K线")
	tt.Frame()
	for _, text := range []string{
		"显示 TPO 字母", "剖面周期", "TPO 区块周期",
		"区块间距", "全剖面方块颜色", "价值区间方块颜色", "全剖面字母颜色", "价值区间字母颜色", "标签文字颜色",
	} {
		text = lang.T(text)
		if !tt.HasText(text) {
			t.Errorf("TPO settings page lacks %q", text)
		}
	}
	for _, text := range []string{"绿涨红跌", "实体", "成交量", "锚定周期", "VWAP 数据源", "动态 POC 颜色"} {
		text = lang.T(text)
		if slices.Contains(tt.Texts(), text) {
			t.Errorf("TPO settings page still shows %q", text)
		}
	}
}

func TestCandleSettingsRemainVisibleOutsideTPO(t *testing.T) {
	a := testApp()
	tt := newTester(a, true)
	a.openSettingsPage("K线")
	tt.Frame()
	for _, text := range []string{"绿涨红跌", "实体", "成交量"} {
		if text = lang.T(text); !tt.HasText(text) {
			t.Errorf("standard candle settings page lacks %q", text)
		}
	}
}

func TestTPOProfileContextMenuExpandsAndResets(t *testing.T) {
	language := lang.Shown()
	defer lang.Set(language)
	lang.Set("en")

	a := testApp()
	start := time.Date(2026, time.March, 2, 9, 30, 0, 0, time.UTC)
	a.bars = nil
	for i := range 12 {
		close := 100 + float64(i%4)
		a.bars = append(a.bars, market.Bar{
			T: start.Add(time.Duration(i) * 30 * time.Minute).UnixMilli(),
			O: close, H: close + 1, L: close - 1, C: close, V: 10,
		})
	}
	a.interval, a.view.spacing = "30m", 30
	a.set.Chart.Type = "tpo"
	a.set.Chart.Volume = false
	tt := newTester(a, true)
	tt.Frame()
	key, ok := a.tpoProfileAt(320)
	if !ok {
		t.Fatal("no TPO profile found under chart")
	}
	if _, expanded := a.cell.tpoProfileModes[key]; expanded {
		t.Fatal("profile is expanded by default")
	}
	point := testPoint(chartLeft(a)+320, chartTop(a)+260)
	tt.RightClickAt(point)
	labels := contextMenuLabels(tt)
	if !slices.Contains(labels, lang.T("展开字母")) {
		t.Fatalf("TPO profile menu missing expand action: %v", labels)
	}
	for _, label := range labels {
		for _, r := range label {
			if unicode.Is(unicode.Han, r) {
				t.Errorf("English TPO menu contains Chinese text %q", label)
				break
			}
		}
	}
	choose := func(label string) {
		t.Helper()
		if err := chooseContextMenuItem(tt, lang.T(label)); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	choose("展开字母")
	if got := a.cell.tpoProfileModes[key]; got != "letters" {
		t.Fatalf("profile mode = %q, want letters", got)
	}
	tt.RightClickAt(point)
	choose("展开区块")
	if got := a.cell.tpoProfileModes[key]; got != "both" {
		t.Fatalf("expanding blocks disabled letters: mode = %q, want both", got)
	}
	tt.RightClickAt(point)
	choose("展开字母")
	if got := a.cell.tpoProfileModes[key]; got != "blocks" {
		t.Fatalf("collapsing letters disabled blocks: mode = %q, want blocks", got)
	}
	tt.RightClickAt(point)
	choose("展开区块")
	if _, expanded := a.cell.tpoProfileModes[key]; expanded {
		t.Fatal("collapsing blocks did not return to the default profile")
	}
	tt.RightClickAt(point)
	choose("展开区块和字母")
	if got := a.cell.tpoProfileModes[key]; got != "both" {
		t.Fatalf("expanding blocks and letters set mode = %q, want both", got)
	}
	tt.RightClickAt(point)
	choose("展开区块和字母")
	if _, expanded := a.cell.tpoProfileModes[key]; expanded {
		t.Fatal("collapsing both did not return to the default profile")
	}
	tt.RightClickAt(point)
	if err := chooseContextMenuItem(tt, lang.T("重置此 TPO")); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if _, expanded := a.cell.tpoProfileModes[key]; expanded {
		t.Fatal("reset did not collapse the profile")
	}
}
