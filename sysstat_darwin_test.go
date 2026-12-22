//go:build darwin

package main

import (
	"testing"
	"time"
)

const vmSample = `Mach Virtual Memory Statistics: (page size of 16384 bytes)
Pages free:                                    46813.
Pages active:                                 680424.
Pages wired down:                             250071.
Pages purgeable:                                4775.
"Translation faults":                     5645036737.
File-backed pages:                            462349.
Anonymous pages:                              897323.
Pages occupied by compressor:                 382726.
`

func TestVMBreakdown(t *testing.T) {
	app, wired, comp, cached, free, ok := vmBreakdown(vmSample)
	if !ok {
		t.Fatal("not parsed")
	}
	const page = 16384
	if app != (897323-4775)*page || wired != 250071*page || comp != 382726*page || cached != (462349+4775)*page || free != 46813*page {
		t.Errorf("app=%d wired=%d comp=%d cached=%d free=%d", app, wired, comp, cached, free)
	}
	if _, _, _, _, _, ok := vmBreakdown("garbage"); ok {
		t.Error("garbage must not parse")
	}
}

func TestParseIostat(t *testing.T) {
	out := `              disk0               disk4               disk5       cpu    load average
    KB/t  tps  MB/s     KB/t  tps  MB/s     KB/t  tps  MB/s  us sy id   1m   5m   15m
   35.77  497 17.37     3.85    0  0.00    58.12    0  0.01  10  5 84  11.90 20.35 20.07
    7.01 1218  8.34     0.00    0  0.00     0.00    0  0.00  16  7 77  11.90 20.35 20.07
`
	u, s, i, l, ok := parseIostat(out)
	if !ok || u != 16 || s != 7 || i != 77 || l != 11.9 {
		t.Errorf("iostat: %v %v %v %v %v", u, s, i, l, ok)
	}
	if _, _, _, _, ok := parseIostat("garbage"); ok {
		t.Error("garbage must not parse")
	}
}

func TestSwapCountersAndOps(t *testing.T) {
	in, out := swapCounters("Pageins: 5.\nSwapins:                                  1234.\nSwapouts:                                 5678.\n")
	if in != 1234 || out != 5678 {
		t.Errorf("swap counters %d %d", in, out)
	}
}

func TestLiveSampleIsCheap(t *testing.T) {
	// the sampler must give sane numbers without the heavy `top`
	start := time.Now()
	y := sampleSys()
	if !y.OK || y.MemTotal <= 0 || y.Cores <= 0 {
		t.Fatalf("sample: %+v", y)
	}
	if sum := y.CPUUser + y.CPUSys + y.CPUIdle; sum < 90 || sum > 110 {
		t.Errorf("cpu percentages add up to %.1f", sum)
	}
	if y.FreePct <= 0 || y.FreePct > 100 || y.Level < 1 {
		t.Errorf("free %d level %d", y.FreePct, y.Level)
	}
	if time.Since(start) > 4*time.Second {
		t.Errorf("sampling took %v", time.Since(start))
	}
}
