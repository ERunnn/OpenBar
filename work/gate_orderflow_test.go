package main

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	"candle/deriv"
	"candle/market"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestGateIndicatorAvailability(t *testing.T) {
	a := testApp()
	for _, symbol := range []string{"GATE:BTC_USDT", "GATE:BTC_USDT.P"} {
		a.symbol = symbol
		derivatives := symbol == "GATE:BTC_USDT.P"
		for _, key := range []string{"cvd", "svwap", "bigtrades", "micro", "spcvd", "obi", "heatmap", "oi", "liq", "liqmap"} {
			kind, ok := kindOf(key)
			if !ok {
				t.Fatalf("missing indicator %s", key)
			}
			status := kind.live.(liveStatus)
			info, ok := status.status(a)
			want := derivatives || key != "oi" && key != "liq" && key != "liqmap"
			if ok != want {
				t.Errorf("%s %s enabled = %v (%s), want %v", symbol, key, ok, info, want)
			}
		}
		_, hasTrades := a.tradesOf(symbol)
		_, hasOI := a.derivsOf(symbol)
		_, hasLiq := a.liqsOf(symbol)
		if !hasTrades || hasOI != derivatives || hasLiq != derivatives {
			t.Errorf("%s: trades=%v OI=%v liquidations=%v", symbol, hasTrades, hasOI, hasLiq)
		}
	}
	newTester(a, true)
}

func TestGateLiquidationProfileToggle(t *testing.T) {
	a := testApp()
	a.symbol = "GATE:BTC_USDT.P"
	a.indicators = []indicator{{Kind: "liqmap", Params: []float64{1, 0}}}
	m := deriv.Map{Times: []int64{1}, Range: deriv.Range{Min: 10, Max: 12}, Bins: 2, Scale: 10, Long: []float32{8, 0}, Short: []float32{0, 10}}
	a.lmap = &liqMapState{sym: a.symbol, gen: a.gen, win: 1, m: compactLiqMap(m)}
	render := func(show float64) []byte {
		a.indicators[0].Params[1] = show
		tt := ui.NewTester(func() {
			ui.Box().Style(s.Width(100), s.Height(30)).Draw(func(p *ui.Painter, r ui.Rect) {
				p.Fill(r, s.Hex("#252525"), 0)
				a.drawLiqProfile(p, r, func(v float64) float32 { return float32(12-v) * 10 }, palette{down: s.Hex("#fb5252"), up: s.Hex("#38b192")})
			})
		}, 100, 30)
		tt.Frame()
		return tt.Image().Pix
	}
	if bytes.Equal(render(0), render(1)) {
		t.Fatal("liquidation distribution option did not change the chart")
	}
}

func TestGateLiquidationMapLive(t *testing.T) {
	if os.Getenv("CANDLE_LIVE") == "" {
		t.Skip("CANDLE_LIVE is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	g := market.Gate{HTTP: &http.Client{Timeout: 10 * time.Second}, Perp: true}
	for _, window := range liqMapWindows {
		t.Run(window.name, func(t *testing.T) {
			m, err := loadLiqMap(ctx, g, "GATE:BTC_USDT.P", window)
			if err != nil || len(m.Times) < window.bars || m.Scale <= 0 {
				t.Fatalf("Gate heatmap %s: %d columns, scale %g, %v", window.name, len(m.Times), m.Scale, err)
			}
		})
	}
}
