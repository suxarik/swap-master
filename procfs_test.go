package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const meminfoFixture = `MemTotal:       32768000 kB
MemFree:         1024000 kB
MemAvailable:   12288000 kB
Buffers:          512000 kB
Cached:          8192000 kB
SwapTotal:       8388608 kB
SwapFree:        2097152 kB
AnonPages:      14336000 kB
Shmem:           1024000 kB
SReclaimable:     768000 kB
SUnreclaim:       256000 kB
KernelStack:       32000 kB
PageTables:       128000 kB
Percpu:            16000 kB
HugePages_Total:       0
`

func TestParseKVAndMeminfo(t *testing.T) {
	mi := parseKV(meminfoFixture)
	if mi["MemTotal"] != 32768000*1024 || mi["HugePages_Total"] != 0 {
		t.Errorf("MemTotal=%d", mi["MemTotal"])
	}
	app, kernel, comp, cached, free := memBreakdown(mi, 5<<20)
	if app != (14336000+1024000)*1024 {
		t.Errorf("app = %d", app)
	}
	if kernel != (256000+32000+128000+16000)*1024 {
		t.Errorf("kernel = %d", kernel)
	}
	if comp != 5<<20 || free != 1024000*1024 {
		t.Errorf("comp=%d free=%d", comp, free)
	}
	if cached != (8192000-1024000+512000+768000)*1024 {
		t.Errorf("cached = %d (shared memory must not be counted twice)", cached)
	}
}

func TestSwapOffCheck(t *testing.T) {
	mi := parseKV(meminfoFixture) // 6 GiB swapped, 11.7 GiB available
	if err := swapOffCheck(mi); err != nil {
		t.Errorf("plenty of RAM, got %v", err)
	}
	mi["MemAvailable"] = 4 << 30
	if err := swapOffCheck(mi); err == nil || !strings.Contains(err.Error(), "OOM") {
		t.Errorf("must refuse when swapped data does not fit: %v", err)
	}
	mi["SwapFree"] = mi["SwapTotal"]
	if err := swapOffCheck(mi); err == nil || !strings.Contains(err.Error(), "already empty") {
		t.Errorf("empty swap: %v", err)
	}
}

func TestParseStatus(t *testing.T) {
	s := parseStatus("Name:\tfirefox\nUmask:\t0022\nPPid:\t4321\nUid:\t1000\t1000\t1000\t1000\nVmRSS:\t  204800 kB\nVmSwap:\t   10240 kB\n")
	if s.Name != "firefox" || s.PPID != 4321 || s.UID != 1000 || s.RSS != 204800*1024 || s.Swap != 10240*1024 {
		t.Errorf("%+v", s)
	}
}

const smapsFixture = `55d0c0a00000-55d0c0a21000 rw-p 00000000 00:00 0                          [heap]
Size:                132 kB
Swap:                 40 kB
7f0000000000-7f0000100000 rw-p 00000000 00:00 0
Size:               1024 kB
Swap:                100 kB
7f1000000000-7f1000200000 r-xp 00000000 08:01 1234                       /usr/lib/x86_64-linux-gnu/libxul.so
Size:               2048 kB
Swap:                 60 kB
7f2000000000-7f2000100000 rw-p 00000000 00:00 0
Swap:                 20 kB
7ffc00000000-7ffc00021000 rw-p 00000000 00:00 0                          [stack]
Swap:                  0 kB
`

func TestParseSmaps(t *testing.T) {
	cats := parseSmaps(smapsFixture)
	want := []Cat{{"[anon]", 120 * 1024}, {"libxul.so", 60 * 1024}, {"[heap]", 40 * 1024}}
	if len(cats) != len(want) {
		t.Fatalf("cats = %v", cats)
	}
	for i, w := range want {
		if cats[i] != w {
			t.Errorf("cat %d = %v, want %v", i, cats[i], w)
		}
	}
}

func TestParsePressureCPUAndCounters(t *testing.T) {
	some, full := parsePSI("some avg10=12.50 avg60=3.00 avg300=1.00 total=123\nfull avg10=4.25 avg60=1.00 avg300=0.50 total=99\n")
	if some != 12.5 || full != 4.25 {
		t.Errorf("psi %v %v", some, full)
	}
	for _, c := range []struct {
		some, full float64
		want       int
	}{{0, 0, 1}, {12, 0, 2}, {2, 3.5, 2}, {35, 0, 4}, {5, 11, 4}} {
		if got := levelFromPSI(c.some, c.full); got != c.want {
			t.Errorf("level(%v,%v) = %d, want %d", c.some, c.full, got, c.want)
		}
	}
	cpu := parseCPUStat("cpu  100 20 50 800 30 5 15 10 0 0\ncpu0 1 1 1 1 1 1 1 1 0 0\n")
	if cpu.user != 120 || cpu.sys != 70 || cpu.idle != 830 || cpu.total != 1030 {
		t.Errorf("cpu %+v", cpu)
	}
	if parseLoadavg("6.25 5.10 4.00 3/812 12345\n") != 6.25 {
		t.Error("loadavg")
	}
	in, out := parseVmstat("nr_free_pages 1\npswpin 500\npswpout 900\npgfault 7\n")
	if in != 500 || out != 900 {
		t.Errorf("vmstat %d %d", in, out)
	}
	r, w := parseDiskstats("   8 0 sda 100 0 0 0 200 0 0 0\n   8 1 sda1 90 0 0 0 190 0 0 0\n 259 0 nvme0n1 10 0 0 0 20 0 0 0\n   7 0 loop0 5 0 0 0 5 0 0 0\n",
		func(n string) bool { return n == "sda" || n == "nvme0n1" })
	if r != 110 || w != 220 {
		t.Errorf("disk %d %d (partitions and loop devices must not be counted)", r, w)
	}
	files := parseSwaps("Filename\t\t\t\tType\t\tSize\t\tUsed\t\tPriority\n/swapfile                               file\t\t4194300\t\t1000\t\t-2\n/dev/zram0                              partition\t8192\t\t0\t\t100\n")
	if len(files) != 2 || files[0].Path != "/swapfile" || files[0].Size != 4194300*1024 {
		t.Errorf("swaps %v", files)
	}
}

func TestDiffSys(t *testing.T) {
	a := readings{cpu: cpuTimes{user: 100, sys: 50, idle: 850, total: 1000}, swpin: 0, swpout: 0, reads: 10, writes: 20}
	b := readings{cpu: cpuTimes{user: 160, sys: 80, idle: 960, total: 1200}, swpin: 256, swpout: 512, reads: 110, writes: 520}
	s := diffSys(a, b, 2, 4096)
	if !near(s.CPUUser, 30) || !near(s.CPUSys, 15) || !near(s.CPUIdle, 55) {
		t.Errorf("cpu %v %v %v", s.CPUUser, s.CPUSys, s.CPUIdle)
	}
	if s.SwapInBps != 256*4096/2 || s.SwapOutBps != 512*4096/2 {
		t.Errorf("swap rates %v %v", s.SwapInBps, s.SwapOutBps)
	}
	if s.ReadIOPS != 50 || s.WriteIOPS != 250 {
		t.Errorf("iops %v %v", s.ReadIOPS, s.WriteIOPS)
	}
}

// fakeProc builds a miniature /proc and /sys in a temp dir.
func fakeProc(t *testing.T) fsRoots {
	t.Helper()
	root := t.TempDir()
	r := fsRoots{filepath.Join(root, "proc"), filepath.Join(root, "sys")}
	write := func(p, s string) {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	proc := func(pid int, name string, ppid int, swapKB, rssKB int, cmdline string, smaps string) {
		d := fmt.Sprintf("%s/%d", r.proc, pid)
		write(d+"/status", fmt.Sprintf("Name:\t%s\nPPid:\t%d\nUid:\t0\t0\t0\t0\nVmRSS:\t%d kB\nVmSwap:\t%d kB\n", name, ppid, rssKB, swapKB))
		write(d+"/cmdline", cmdline)
		if smaps != "" {
			write(d+"/smaps", smaps)
			write(d+"/smaps_rollup", "Rss: 100 kB\nPss:   80000 kB\n")
		}
	}
	proc(100, "firefox", 1, 220, 204800, "/usr/lib/firefox/firefox\x00--new-window\x00", smapsFixture)
	proc(101, "gopls", 100, 0, 1000, "gopls\x00", "")
	proc(2, "kthreadd", 0, 0, 0, "", "")
	proc(300, "java", 1, 500, 90000, "/usr/bin/java\x00-jar\x00app.jar\x00", "") // swapped, smaps unreadable
	write(r.proc+"/meminfo", meminfoFixture)
	write(r.proc+"/swaps", "Filename Type Size Used Priority\n/swapfile file 4194300 1000 -2\n")
	write(r.proc+"/loadavg", "3.50 2.00 1.00 1/100 5\n")
	write(r.proc+"/pressure/memory", "some avg10=12.00 avg60=1.00 avg300=0.00 total=1\nfull avg10=0.00 avg60=0.00 avg300=0.00 total=0\n")
	write(r.sys+"/block/zram0/mm_stat", "1000000 400000 500000 0 0 0 0 0\n")
	return r
}

func TestCollectProcsFromFakeProc(t *testing.T) {
	r := fakeProc(t)
	res, err := collectProcsFS(r, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.Total != 4 {
		t.Errorf("total = %d", res.Total)
	}
	if len(res.Procs) != 2 {
		t.Fatalf("processes with swap = %d", len(res.Procs))
	}
	var ff, jv Proc
	for _, p := range res.Procs {
		switch p.PID {
		case 100:
			ff = p
		case 300:
			jv = p
		}
	}
	if ff.Swapped != 220*1024 || ff.Name != "firefox" || ff.PPID != 1 || ff.App == "" {
		t.Errorf("firefox = %+v", ff)
	}
	if ff.Footprint != 80000*1024 {
		t.Errorf("footprint should be PSS, got %d", ff.Footprint)
	}
	if len(ff.Cats) != 3 || ff.Cats[0].Name != "[anon]" {
		t.Errorf("firefox categories = %v", ff.Cats)
	}
	if len(jv.Cats) != 1 || jv.Cats[0].Name != "[no breakdown]" || res.Skipped != 1 {
		t.Errorf("unreadable smaps: cats=%v skipped=%d", jv.Cats, res.Skipped)
	}
	if k := res.All[2]; k.Path != "[kthreadd]" || k.Swapped != 0 {
		t.Errorf("kernel thread = %+v", k)
	}
	if p := res.All[101]; p.Path != "gopls" || p.PPID != 100 {
		t.Errorf("relative cmdline path: %+v", p)
	}
}

func TestFakeProcSystemFiles(t *testing.T) {
	r := fakeProc(t)
	if u := swapUsageFS(r); u.Total != 8388608*1024 || u.Used != 6291456*1024 {
		t.Errorf("swap usage %+v", u)
	}
	if f := swapFilesFS(r); len(f) != 1 || f[0].Path != "/swapfile" {
		t.Errorf("swap files %v", f)
	}
	if c := fullCommandFS(r, 100); c != "/usr/lib/firefox/firefox --new-window" {
		t.Errorf("cmdline = %q", c)
	}
	if z := zramUsedFS(r); z != 500000 {
		t.Errorf("zram = %d", z)
	}
	s := sampleSysFS(r, 0)
	if !s.OK || s.Level != 2 || s.FreePct != 37 || s.Load1 != 3.5 || s.Compressor != 500000 {
		t.Errorf("sys %+v", s)
	}
	if s.MemUsed != s.App+s.Wired+s.Compressor || s.MemTotal != 32768000*1024 {
		t.Errorf("memory split %+v", s)
	}
	if p, ok := samplePIDFS(r, 100); !ok || p.Swapped != 220*1024 || p.Footprint != 80000*1024 {
		t.Errorf("pid sample %+v %v", p, ok)
	}
	if _, ok := samplePIDFS(r, 999); ok {
		t.Error("a missing pid must not sample")
	}
}

func near(a, b float64) bool {
	d := a - b
	return d > -1e-9 && d < 1e-9
}
