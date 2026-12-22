package main

import (
	"strings"
	"testing"
	"time"
)

func TestSparkline(t *testing.T) {
	if got := sparkline([]float64{0, 5, 10}, 5, 10); got != "  ▁▄█" {
		t.Errorf("got %q", got)
	}
	if got := sparkline([]float64{1, 2, 3, 4}, 2, 4); got != "▆█" {
		t.Errorf("newest values must win, got %q", got)
	}
	if got := sparkline([]float64{0, 0, 0}, 3, 0); got != "▁▁▁" {
		t.Errorf("flat series, got %q", got)
	}
	if sparkline(nil, 0, 1) != "" {
		t.Error("zero width must be empty")
	}
}

func TestHistoryView(t *testing.T) {
	m := newModel()
	m.w = 140
	if !strings.Contains(m.historyView(), "collecting") {
		t.Error("expected a placeholder before two samples")
	}
	base := time.Now()
	for i := 0; i < 10; i++ {
		m.hist = append(m.hist, Sys{OK: true, At: base.Add(time.Duration(i) * 3 * time.Second),
			SwapOutBps: float64(i) * 8 * (1 << 20), CPUUser: 40, MemTotal: 32 << 30, Level: 1})
	}
	v := m.historyView()
	for _, want := range []string{"history", "pressure", "swap out", "CPU", "disk", "MB/s", "last 27s"} {
		if !strings.Contains(v, want) {
			t.Errorf("history lacks %q:\n%s", want, v)
		}
	}
}
