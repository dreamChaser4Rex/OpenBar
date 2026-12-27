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
	if got := tpoCellSquare(12, 24, 10, 6); got.X != 9 || got.Y != 21 || got.W != 6 || got.H != 6 {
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
		} else if split || collapsed.x != 10 || collapsed.width != 100 || expanded != collapsed {
			t.Errorf("shared profile region for %+v: collapsed=%+v expanded=%+v split=%v", state, collapsed, expanded, split)
		}
	}
}

func TestTPOZoomIsCappedWithoutChangingOtherCharts(t *testing.T) {
	a := testApp()
	a.setChartType("tpo")
	if got := a.widest(); got != tpoMaxSpacing {
		t.Fatalf("TPO max bar spacing = %v, want %v", got, tpoMaxSpacing)
	}
	a.setChartType("")
	if got := a.widest(); got != maxSpacing {
		t.Fatalf("candle max bar spacing = %v, want %v", got, maxSpacing)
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

	want := defaultStyle()
	want.TPO.ShowIB, want.TPO.Rows, want.TPO.WidthPct = false, 120, 55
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
	if got.TPO.ShowIB || got.TPO.Rows != 120 || got.TPO.WidthPct != 55 ||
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
		"全剖面方块颜色", "价值区间方块颜色", "全剖面字母颜色", "价值区间字母颜色", "标签文字颜色",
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
