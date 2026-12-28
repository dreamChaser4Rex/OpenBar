package pine

import (
	"strings"
	"testing"
	"time"

	"candle/lang"
	"candle/market"
)

func TestImportedExchangeTimezoneShim(t *testing.T) {
	before := lang.Shown()
	t.Cleanup(func() { lang.Set(before) })
	lang.Set("en")

	src := `//@version=6
indicator("Imported timezone")
import boitoki/AwesomeColor/4 as ac
import n00btraders/Timezone/1 as tz
zone = input.enum(tz.TimezoneID.EXCHANGE, "Timezone")
if barstate.islast
    label.new(bar_index, high, str.format_time(time, "yyyy-MM-dd", tz.tostring(zone)))
plot(timestamp(year = year(time), month = month(time), day = dayofmonth(time), hour = 0, minute = 0, second = 0, timezone = tz.tostring(zone)))
`
	s, err := Compile(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Warnings) != 2 || !strings.Contains(s.Warnings[0].Msg, "unused") || !strings.Contains(s.Warnings[1].Msg, "Exchange") {
		t.Fatalf("import warnings = %+v", s.Warnings)
	}
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	bar := market.Bar{T: time.Date(2026, 1, 2, 1, 0, 0, 0, time.UTC).UnixMilli(), O: 1, H: 2, L: 0, C: 1, V: 1}
	m := s.Run(nil, []market.Bar{bar}, nil, 0, Env{IntervalMs: 3_600_000, Period: "60", Loc: loc})
	if m.Err != nil {
		t.Fatal(m.Err)
	}
	labels := m.Labels()
	if len(labels) != 1 || labels[0].Text != "2026-01-01" {
		t.Fatalf("exchange-timezone label = %+v", labels)
	}
	want := time.Date(2026, 1, 1, 0, 0, 0, 0, loc).UnixMilli()
	checkPlot(t, m, 0, float64(want))
}
