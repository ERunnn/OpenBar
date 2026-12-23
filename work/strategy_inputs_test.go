package main

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"candle/lang"
)

// everyInput has an input of each kind, titles that repeat, and inputs that
// are not to be set.
const everyInput = `//@version=6
strategy("Every Input", overlay = true, initial_capital = 5000, commission_type = strategy.commission.percent, commission_value = 0.04)
len = input.int(9, "Length", minval = 2, maxval = 200, group = "Fast")
len2 = input.int(21, "Length", minval = 2, maxval = 200, group = "Slow")
shift = input.float(-0.5, "+Shift", minval = -5, maxval = 5)
short = input.bool(true, "Allow Short")
mode = input.string("=EMA", "Mode", options = ["=EMA", "-SMA", "'Raw"])
src = input.source(hl2, "Source")
from = input.time(timestamp(2020, 1, 2, 3, 4), "Start")
tf = input.timeframe("240", "Higher TF")
col = input.color(#2962ff80, "Line Color")
mult = input.int(10, "Multiplier", options = [10, 20])
session = input.session("0930-1600", "Session")
a = mode == "-SMA" ? ta.sma(src, len) : ta.ema(src, len)
b = ta.ema(close, len2)
if ta.crossover(a, b + shift) and time > from
    strategy.entry("L", strategy.long)
if ta.crossunder(a, b + shift)
    if short
        strategy.entry("S", strategy.short)
    else
        strategy.close("L")
plot(a, "A", color = col)
`

// strategyApp has the strategy src on the chart, over 600 hourly bars.
func strategyApp(t *testing.T, src string) (*application, *indicator) {
	t.Helper()
	a, dir := customApp(t)
	a.bars = readmeBars(600, 3_600_000)
	write(t, filepath.Join(dir, "S.pine"), src)
	files, _ := readScripts(dir, nil)
	a.takeScripts(files, false)
	ind := findInd(a, "pine:S")
	if ind == nil {
		t.Fatal("the strategy is not on the chart")
	}
	return a, ind
}

// exportedWorkbook is the workbook the report's export button saves.
func exportedWorkbook(t *testing.T, a *application) []byte {
	t.Helper()
	var saved []byte
	a.saveXLSX = func(name string, data []byte) (string, error) { saved = data; return name, nil }
	a.stratOpen = true
	tt := newTester(a, true)
	click(t, tt, lang.T("导出 Excel"))
	a.stratOpen = false
	if saved == nil {
		t.Fatal("nothing was saved")
	}
	return saved
}

// The workbook's last sheet says what the backtest ran on, and each input
// as the settings show it.
func TestStrategyExcelListsInputs(t *testing.T) {
	a, ind := strategyApp(t, everyInput)
	ind.Params[0], ind.Params[4] = 12, 1
	a.stratRange.Preset = "30d"
	sheet := readXLSXSheet(t, exportedWorkbook(t, a), 5)

	day := func(i int) string { return time.UnixMilli(a.bars[i].T).Format("2006-01-02") }
	want := []struct {
		name  string
		value xlsxTestCell
	}{
		{"回测背景", xlsxTestCell{}},
		{"策略", xlsxTestCell{text: "Every Input"}},
		{"品种", xlsxTestCell{text: "BTC/USDT"}},
		{"周期", xlsxTestCell{text: "1小时"}},
		{"日期范围", xlsxTestCell{text: day(0) + " ~ " + day(599)}},
		{"初始资金", xlsxTestCell{"5000", true}},
		{"手续费", xlsxTestCell{text: "0.04%"}},
		{"", xlsxTestCell{}},
		{"参数", xlsxTestCell{text: "数值"}},
		{"Length (Fast)", xlsxTestCell{"12", true}},
		{"Length (Slow)", xlsxTestCell{"21", true}},
		{"+Shift", xlsxTestCell{"-0.5", true}},
		{"Allow Short", xlsxTestCell{text: "true"}},
		{"Mode", xlsxTestCell{text: "-SMA"}},
		{"Source", xlsxTestCell{text: "(高+低)/2"}},
		{"Start", xlsxTestCell{text: "2020-01-02 03:04 UTC"}},
		{"Higher TF", xlsxTestCell{text: "4h"}},
		{"Line Color", xlsxTestCell{text: "#2962ff80"}},
		{"Multiplier", xlsxTestCell{"10", true}},
		{"Session", xlsxTestCell{text: "0930-1600"}},
	}
	for i, w := range want {
		if name, value := sheet[fmt.Sprint("A", i+1)].text, sheet[fmt.Sprint("B", i+1)]; name != w.name || value != w.value {
			t.Errorf("row %d = %q %v, want %q %v", i+1, name, value, w.name, w.value)
		}
	}
	if extra, ok := sheet[fmt.Sprint("A", len(want)+1)]; ok {
		t.Errorf("a row too many: %v", extra)
	}
}

// The dates are of the bars the result came from: the days chosen, or the
// whole chart when no bar is in them and the report falls back to it.
func TestStrategyExcelDatesAreTheResults(t *testing.T) {
	a, _ := strategyApp(t, everyInput)
	day := func(i int) string { return time.UnixMilli(a.bars[i].T).Format("2006-01-02") }
	a.stratRange.Preset, a.stratRange.From, a.stratRange.To = "custom", day(200), day(400)
	if got, want := readXLSXSheet(t, exportedWorkbook(t, a), 5)["B5"].text, day(200)+" ~ "+day(400); got != want {
		t.Errorf("chosen days: %q, want %q", got, want)
	}
	a.stratRange.From, a.stratRange.To = "2001-01-01", "2001-02-01"
	if got, want := readXLSXSheet(t, exportedWorkbook(t, a), 5)["B5"].text, day(0)+" ~ "+day(599); got != want {
		t.Errorf("days without bars: %q, want %q", got, want)
	}
}
