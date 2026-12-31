package main

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"candle/lang"
)

var (
	tpoPeriods = []option{
		{"1m", "1 分钟"}, {"5m", "5 分钟"}, {"15m", "15 分钟"}, {"30m", "30 分钟"},
		{"1h", "1 小时"}, {"2h", "2 小时"}, {"4h", "4 小时"}, {"12h", "12 小时"},
		{"1d", "1 天"}, {"1w", "1 周"}, {"1M", "1 月"}, {"3M", "3 个月"}, {"12M", "12 个月"},
	}
	tpoBlocks = []option{
		{"1m", "1 分钟"}, {"5m", "5 分钟"}, {"15m", "15 分钟"}, {"30m", "30 分钟"},
		{"1h", "1 小时"}, {"2h", "2 小时"}, {"4h", "4 小时"}, {"12h", "12 小时"}, {"1d", "1 天"},
	}
	tpoTagModes = []option{{"Prefix", "周期前缀"}, {"Date", "开始日期"}}
	tpoIBModes  = []option{{"blocks", "TPO 区块"}, {"custom", "自定义时间"}}
	tpoIBZones  = []option{
		{"Exchange", "交易所"}, {"America/New_York", "纽约"}, {"America/Chicago", "芝加哥"},
		{"Europe/London", "伦敦"}, {"Europe/Berlin", "柏林"}, {"Asia/Kolkata", "加尔各答"},
		{"Asia/Tokyo", "东京"}, {"UTC", "UTC"},
	}
)

func (a *application) tpoSettingsPage(t *ui.Theme, k palette) {
	cfg := &a.set.Chart.TPO
	number := func(name, key string, value, low, high, step float64, set func(float64)) {
		row(name, func() {
			v := ui.NewSignal(value)
			ui.NumberInput(v, low, high, step).OnChange(func() {
				set(v.Peek())
				a.publishUI()
				a.cell.repaintData()
			}).Key("tpo-"+key).Style(s.Width(140), s.NoShrink(true)).Label(lang.T(name))
		})
	}
	text := func(name, key, value string, set func(string)) {
		row(name, func() {
			v := ui.NewSignal(value)
			ui.TextInput(v).OnChange(func() {
				set(v.Peek())
				a.publishUI()
				a.cell.repaintData()
			}).Key("tpo-"+key).Style(s.Width(240), s.NoShrink(true)).Label(lang.T(name))
		})
	}
	color := func(name string, value *hexColor, fallback func() (s.Color, hexColor)) {
		row(name, func() {
			a.well(t, name, fallback, func(h hexColor) { *value = h })
		})
	}

	section(t, "开关")
	a.checkRow(&cfg.ShowTPO, "显示 TPO 字母", nil)
	a.checkRow(&cfg.ShowIB, "显示初始平衡区间", nil)
	ui.Show(modelValue(a, func() bool { return cfg.ShowIB }), func() {
		rowHint(func() { a.checkRow(&cfg.ExtendIB, "延伸初始平衡区间", nil) })
	})
	a.checkRow(&cfg.ShowSP, "显示单印", nil)
	ui.Show(modelValue(a, func() bool { return cfg.ShowSP }), func() {
		rowHint(func() { a.checkRow(&cfg.ExtendSP, "单印延伸至价格触及", nil) })
	})
	a.checkRow(&cfg.ExtendPOC, "裸 POC 延伸至价格触及", nil)
	a.checkRow(&cfg.ShowVWAP, "显示 VWAP 和带", nil)
	a.checkRow(&cfg.ShowDPOC, "显示动态 POC", nil)
	a.checkRow(&cfg.ShowDVA, "显示动态价值区间高低", nil)
	a.checkRow(&cfg.ShowLabels, "显示 TPO 标签", nil)

	section(t, "TPO 剖面")
	row("剖面周期", func() { a.dropdown("剖面周期", tpoPeriods, cfg.Period, func(v string) { cfg.Period = v }) })
	row("TPO 区块周期", func() { a.dropdown("TPO 区块周期", tpoBlocks, cfg.Block, func(v string) { cfg.Block = v }) })
	sectionNote(t, "剖面或区块周期短于图表周期时，应用无法还原更细的行情数据。")
	number("每个剖面的行数", "rows", float64(cfg.Rows), 10, 500, 1, func(v float64) { cfg.Rows = int(math.Round(v)) })
	number("每行的最小跳动数", "ticks", float64(cfg.Ticks), 0, 1_000_000, 1, func(v float64) { cfg.Ticks = int(math.Round(v)) })
	sectionNote(t, "0 表示根据剖面价格范围自动计算行高。")
	number("价值区间百分比", "value-area", cfg.ValueArea, 1, 100, 1, func(v float64) { cfg.ValueArea = v })
	number("最大剖面宽度百分比", "width", cfg.WidthPct, 5, 100, 1, func(v float64) { cfg.WidthPct = v })
	number("区块间距", "gap", cfg.Gap, 0, 100, 0.5, func(v float64) { cfg.Gap = v })
	number("单印最小行数", "min-single", float64(cfg.MinSP), 1, 500, 1, func(v float64) { cfg.MinSP = int(math.Round(v)) })

	section(t, "标签")
	text("初始平衡标签", "ib-text", lang.T(cfg.IBText), func(v string) { cfg.IBText = v })
	text("价值区间高标签", "vah-text", lang.T(cfg.VAHText), func(v string) { cfg.VAHText = v })
	text("价值区间低标签", "val-text", lang.T(cfg.VALText), func(v string) { cfg.VALText = v })
	text("单印标签", "single-text", lang.T(cfg.SPText), func(v string) { cfg.SPText = v })
	text("裸 POC 标签", "poc-text", lang.T(cfg.POCText), func(v string) { cfg.POCText = v })
	row("周期标签", func() { a.dropdown("周期标签", tpoTagModes, cfg.TagMode, func(v string) { cfg.TagMode = v }) })
	text("周期日期格式", "date-format", cfg.DateFormat, func(v string) { cfg.DateFormat = v })
	sectionNote(t, "日期格式示例：dd MMM、yyyy-MM-dd；支持 HH:mm。")

	section(t, "颜色")
	color("标签文字颜色", &cfg.LabelColor, func() (s.Color, hexColor) { return cfg.LabelColor.or(k.text), cfg.LabelColor })
	color("全剖面方块颜色", &cfg.BlockColor, func() (s.Color, hexColor) { return cfg.BlockColor.or(cfg.ProfileColor.or(k.text)), cfg.BlockColor })
	color("价值区间方块颜色", &cfg.BlockVAColor, func() (s.Color, hexColor) { return cfg.BlockVAColor.or(cfg.VAColor.or(k.accent)), cfg.BlockVAColor })
	color("全剖面字母颜色", &cfg.ProfileColor, func() (s.Color, hexColor) { return cfg.ProfileColor.or(k.text), cfg.ProfileColor })
	color("价值区间字母颜色", &cfg.VAColor, func() (s.Color, hexColor) { return cfg.VAColor.or(k.accent), cfg.VAColor })
	color("POC 颜色", &cfg.POCColor, func() (s.Color, hexColor) { return cfg.POCColor.or(k.down), cfg.POCColor })
	color("单印颜色", &cfg.SinglePrintColor, func() (s.Color, hexColor) { return cfg.SinglePrintColor.or(k.accent.Alpha(0.55)), cfg.SinglePrintColor })

	section(t, "初始平衡区间")
	row("区间确定方式", func() { a.dropdown("区间确定方式", tpoIBModes, cfg.IBMode, func(v string) { cfg.IBMode = v }) })
	ui.Show(modelValue(a, func() bool { return cfg.IBMode == "blocks" }), func() {
		number("TPO 区块数", "ib-blocks", float64(cfg.IBBlocks), 1, 500, 1, func(v float64) { cfg.IBBlocks = int(math.Round(v)) })
	})
	ui.Show(modelValue(a, func() bool { return cfg.IBMode == "custom" }), func() {
		text("自定义开始和结束时间", "ib-session", cfg.IBSession, func(v string) { cfg.IBSession = v })
		row("时区", func() { a.dropdown("时区", tpoIBZones, cfg.IBTimezone, func(v string) { cfg.IBTimezone = v }) })
		sectionNote(t, "时间格式 HHMM-HHMM，例如 0930-1030。")
		ui.Show(modelValue(a, func() bool { return !validTPOIBSession(cfg.IBSession) }), func() {
			sectionNote(t, "时间格式无效：请使用 HHMM-HHMM。")
		})
	})
	color("区间填充颜色", &cfg.IBFill, func() (s.Color, hexColor) { return cfg.IBFill.or(k.accent.Alpha(0.12)), cfg.IBFill })
	color("区间边框颜色", &cfg.IBBorder, func() (s.Color, hexColor) { return cfg.IBBorder.or(k.accent.Alpha(0)), cfg.IBBorder })

}
