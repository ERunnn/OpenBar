package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// mt5Bridge answers as mt5_bridge.py does, and keeps the paths asked for.
type mt5Bridge struct {
	mu    sync.Mutex
	asked []string
	down  bool
}

func (b *mt5Bridge) paths() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.asked)
}

func (b *mt5Bridge) setDown(down bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.down = down
}

func (b *mt5Bridge) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	b.mu.Lock()
	b.asked = append(b.asked, r.URL.Path)
	down := b.down
	b.mu.Unlock()
	if down {
		panic(http.ErrAbortHandler) // as a port nothing answers on
	}
	switch r.URL.Path {
	case "/symbols":
		fmt.Fprint(w, `{"symbols":[
			{"name":"EURUSD.a","description":"Euro vs US Dollar","path":"Forex\\Majors\\EURUSD.a","digits":5,"tick_size":0.00001,"quote":"USD"},
			{"name":"#AAPL","description":"Apple Inc","path":"Stocks\\#AAPL","digits":2,"tick_size":0.01,"quote":"USD"},
			{"name":"Volatility 75 Index","description":"Volatility 75 Index","path":"Synthetics\\Volatility 75 Index","digits":2,"tick_size":0.01,"quote":"USD"}]}`)
	case "/symbol":
		fmt.Fprintf(w, `{"name":%q,"description":"what it is","path":"","digits":2,"tick_size":0.01,"quote":"USD"}`, r.URL.Query().Get("name"))
	case "/candles":
		at := time.Now().Truncate(time.Hour).UnixMilli()
		fmt.Fprintf(w, `{"candles":[{"t":%d,"o":1,"h":3,"l":1,"c":2,"v":10},{"t":%d,"o":2,"h":4,"l":2,"c":3,"v":5}]}`, at-3_600_000, at)
	default:
		http.NotFound(w, r)
	}
}

func mt5App(t *testing.T, set settings) (*application, *mt5Bridge, chan func()) {
	t.Helper()
	b := &mt5Bridge{}
	srv := httptest.NewServer(b)
	t.Cleanup(srv.Close)
	t.Setenv("OPENBAR_MT5_URL", srv.URL)
	a := testAppFrom(set)
	posts := make(chan func(), 256)
	a.post = func(fn func()) { posts <- fn }
	a.spawn = func(fn func()) { go fn() }
	return a, b, posts
}

// Someone with no MetaTrader never has OpenBar ask for its bridge; picking
// MT5 in the search's exchanges does, says what to do while it is not
// running, and lists the broker's symbols once it is.
func TestMT5IsAskedForOnlyWhenPicked(t *testing.T) {
	a, bridge, posts := mt5App(t, defaultSettings())
	bridge.setDown(true)
	tt := newTester(a, false)
	a.openSymSearch("")
	tt.Frame()
	if got := bridge.paths(); len(got) > 0 {
		t.Fatalf("asked the bridge %v with no MT5 market in use", got)
	}

	click(t, tt, "选择交易所")
	tt.Wheel(testPoint(1000, 400), 0, 5000, false, 0)
	tt.Frame()
	click(t, tt, "交易所：MT5")
	drainPosts(t, posts, func() bool { return a.mt5Err != "" })
	tt.Frame()
	tt.Frame()
	if !strings.Contains(a.mt5Err, "mt5_bridge.py") || !tt.HasText(a.mt5Err) || !tt.HasText("设置教程") {
		t.Fatalf("the bridge not running, the search says %q", a.mt5Err)
	}

	bridge.setDown(false)
	click(t, tt, "重试")
	drainPosts(t, posts, func() bool { return len(a.mt5List) == 3 })
	tt.Frame()
	tt.Frame()
	if a.mt5Err != "" || !tt.HasText("#AAPL") || !tt.HasText("Volatility 75 Index") {
		t.Fatalf("the broker's symbols are not listed (%q)", a.mt5Err)
	}
	if n := len(bridge.paths()); n != 2 {
		t.Fatalf("asked the bridge %d times, want once a click: %v", n, bridge.paths())
	}
}

// With an MT5 market watched, opening the search is enough to find the rest.
func TestMT5SymbolsComeForWhoWatchesOne(t *testing.T) {
	set := defaultSettings()
	set.Watch = append(set.Watch, "MT5:EURUSD.a")
	a, _, posts := mt5App(t, set)
	tt := newTester(a, false)
	a.openSymSearch("aapl")
	tt.Frame()
	drainPosts(t, posts, func() bool { return a.mt5List != nil })
	var found []string
	for _, h := range a.foundFor("aapl").hits {
		found = append(found, h.Symbol)
	}
	if !strings.Contains(strings.Join(found, " "), "MT5:#AAPL") {
		t.Fatalf("aapl finds %v", found)
	}
}
