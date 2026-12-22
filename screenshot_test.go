package main

// Not a real test: with SWAPMASTER_SCREENSHOTS=<dir> it renders the app's screens with
// synthetic data (no real processes) as ANSI text. tools/screenshots.sh turns those into
// SVG and PNG for the README, user guide and social card. Without the variable it skips.

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
)

func demoModel(w, h int) model {
	m := newModel()
	m.w, m.h, m.loading = w, h, false

	mk := func(pid, ppid int, name, app, path, user string, swapMB, fpMB, rssMB int64, cats ...Cat) Proc {
		return Proc{PID: pid, PPID: ppid, Name: name, App: app, Path: path, User: user,
			Swapped: swapMB << 20, Footprint: fpMB << 20, RSS: rssMB << 20, Cats: cats}
	}
	c := func(n string, mb int64) Cat { return Cat{n, mb << 20} }
	ff := "/Applications/Firefox.app/Contents/MacOS/"
	vs := "/Applications/Visual Studio Code.app/Contents/"
	procs := []Proc{
		mk(2100, 1, "firefox", "Firefox", ff+"firefox", "dev", 610, 980, 420, c("MALLOC_LARGE", 380), c("__DATA", 160), c("WebKit Malloc", 70)),
		mk(2140, 2100, "Firefox GPU Helper", "Firefox", ff+"gpu-helper.app/Contents/MacOS/Firefox GPU Helper", "dev", 1020, 1300, 540, c("IOSurface", 520), c("MALLOC_LARGE", 340), c("__DATA", 160)),
		mk(2150, 2100, "plugin-container", "Firefox", ff+"plugin-container.app/Contents/MacOS/plugin-container", "dev", 910, 1100, 480, c("MALLOC_LARGE", 560), c("__DATA", 230), c("Stack", 120)),
		mk(2151, 2100, "plugin-container", "Firefox", ff+"plugin-container.app/Contents/MacOS/plugin-container", "dev", 600, 800, 350, c("MALLOC_LARGE", 400), c("__DATA", 200)),
		mk(2152, 2100, "plugin-container", "Firefox", ff+"plugin-container.app/Contents/MacOS/plugin-container", "dev", 450, 640, 300, c("MALLOC_LARGE", 300), c("__DATA", 150)),
		mk(3000, 1, "Code", "Visual Studio Code", vs+"MacOS/Code", "dev", 49, 300, 210, c("__DATA", 30), c("MALLOC_SMALL", 19)),
		mk(3010, 3000, "Code Helper (Renderer)", "Visual Studio Code", vs+"Frameworks/Code Helper (Renderer).app/Contents/MacOS/Code Helper (Renderer)", "dev", 260, 700, 380, c("MALLOC_LARGE", 150), c("__DATA", 110)),
		mk(3020, 3000, "Code Helper (Plugin)", "Visual Studio Code", vs+"Frameworks/Code Helper (Plugin).app/Contents/MacOS/Code Helper (Plugin)", "dev", 420, 650, 330, c("MALLOC_LARGE", 260), c("__DATA", 160)),
		mk(3021, 3020, "gopls", "gopls", "/Users/dev/go/bin/gopls", "dev", 880, 1100, 700, c("MALLOC_LARGE", 610), c("MALLOC_SMALL", 270)),
		mk(3300, 1, "Slack", "Slack", "/Applications/Slack.app/Contents/MacOS/Slack", "dev", 90, 250, 160, c("__DATA", 90)),
		mk(3310, 3300, "Slack Helper (Renderer)", "Slack", "/Applications/Slack.app/Contents/Frameworks/Slack Helper (Renderer).app/Contents/MacOS/Slack Helper (Renderer)", "dev", 480, 700, 420, c("MALLOC_LARGE", 300), c("__DATA", 180)),
		mk(3500, 1, "com.docker.backend", "Docker", "/Applications/Docker.app/Contents/MacOS/com.docker.backend", "dev", 700, 1400, 900, c("MALLOC_LARGE", 500), c("__DATA", 200)),
		mk(4000, 1, "postgres", "postgres", "/opt/homebrew/opt/postgresql@16/bin/postgres", "dev", 120, 300, 180, c("Shared memory", 120)),
		mk(4001, 4000, "postgres", "postgres", "/opt/homebrew/opt/postgresql@16/bin/postgres", "dev", 60, 150, 90, c("Shared memory", 60)),
		mk(4200, 1, "java", "java", "/Library/Java/JavaVirtualMachines/temurin-17.jdk/Contents/Home/bin/java", "dev", 780, 1500, 1100, c("MALLOC_LARGE", 520), c("__DATA", 260)),
		mk(4300, 1, "node", "node", "/opt/homebrew/bin/node", "dev", 540, 900, 640, c("MALLOC_LARGE", 340), c("__DATA", 200)),
		mk(4400, 1, "Python", "Python", "/opt/homebrew/bin/python3.12", "dev", 320, 600, 410, c("MALLOC_LARGE", 220), c("__DATA", 100)),
		mk(555, 1, "Finder", "Finder", "/System/Library/CoreServices/Finder.app/Contents/MacOS/Finder", "dev", 160, 220, 150, c("__DATA", 100), c("IOKit", 60)),
		mk(559, 1, "Dock", "Dock", "/System/Library/CoreServices/Dock.app/Contents/MacOS/Dock", "dev", 48, 90, 70, c("__DATA", 48)),
		mk(400, 1, "WindowServer", "WindowServer", "/System/Library/PrivateFrameworks/SkyLight.framework/Resources/WindowServer", "_windowserver", 210, 800, 600, c("IOSurface", 140), c("__DATA", 70)),
	}
	m.snap = Snapshot{Procs: procs, All: map[int]Proc{}, Total: 312, Root: true, At: time.Now(),
		Swap: SwapUsage{Total: 10 << 30, Used: 8300 << 20, Free: 1940 << 20, Encrypted: true},
		Files: []SwapFile{{"/System/Volumes/VM/swapfile0", 1 << 30}, {"/System/Volumes/VM/swapfile1", 1 << 30}, {"/System/Volumes/VM/swapfile2", 1 << 30},
			{"/System/Volumes/VM/swapfile3", 1 << 30}, {"/System/Volumes/VM/swapfile4", 1 << 30}, {"/System/Volumes/VM/swapfile5", 1 << 30},
			{"/System/Volumes/VM/swapfile6", 1 << 30}, {"/System/Volumes/VM/swapfile7", 1 << 30}, {"/System/Volumes/VM/swapfile8", 1 << 30}, {"/System/Volumes/VM/swapfile9", 1 << 30}}}
	for _, p := range procs {
		m.snap.All[p.PID] = p
	}

	// a story: calm, a burst of swapping while something big starts, then settling
	base := time.Now().Add(-6 * time.Minute)
	for i := 0; i < 120; i++ {
		burst := 0.0
		if i > 60 && i < 85 {
			x := float64(i - 60)
			if i > 72 {
				x = float64(85 - i)
			}
			burst = x * 7 * (1 << 20)
		}
		swapUsed := int64(7600+i*6) << 20
		y := Sys{OK: true, At: base.Add(time.Duration(i) * 3 * time.Second),
			SwapOutBps: burst, SwapInBps: burst / 3,
			CPUUser: 22 + float64((i*7)%23), CPUSys: 8 + float64((i*3)%6), Load1: 5.5 + float64(i%12)/6, Cores: 12,
			ReadIOPS: 400 + float64((i*53)%900) + burst/(1<<18), WriteIOPS: 700 + float64((i*91)%1500) + burst/(1<<17),
			MemTotal: 32 << 30, App: int64(13200+i*3) << 20, Wired: 3800 << 20, Compressor: int64(5400+i*4) << 20, Cached: int64(7800-i*5) << 20, Unused: 350 << 20,
			FreePct: 66 - i/12, Level: 1, Swap: SwapUsage{Total: 10 << 30, Used: swapUsed}}
		if burst > 25<<20 {
			y.Level = 2
		}
		y.MemUsed = y.App + y.Wired + y.Compressor
		m.hist = append(m.hist, y)
	}
	m.sys = m.hist[len(m.hist)-1]
	m.sys.SwapOutBps, m.sys.SwapInBps = 0, 0
	m.sys.Level = 2
	m.hist[len(m.hist)-1] = m.sys

	// per-process history for the details screen (gopls grows, then a burst, then steady)
	t0 := time.Now().Add(-4 * time.Minute)
	for i := 0; i < 120; i++ {
		var v int
		switch {
		case i < 30:
			v = 150 + i*4
		case i < 60:
			v = 270 + (i-30)*9
		case i < 80:
			v = 540 + (i-60)*17
		case i < 100:
			v = 880 - (i-80)*12
		default:
			v = 640 + (i-100)*3
		}
		m.recordPID(3021, "gopls", PSample{At: t0.Add(time.Duration(i) * 2 * time.Second), Swapped: int64(v) << 20, Footprint: int64(900+v/4) << 20, RSS: int64(500+v/5) << 20})
	}
	return m
}

func TestScreenshots(t *testing.T) {
	dir := os.Getenv("SWAPMASTER_SCREENSHOTS")
	if dir == "" {
		t.Skip("set SWAPMASTER_SCREENSHOTS=<dir> to render documentation screenshots")
	}
	lipgloss.SetColorProfile(termenv.ANSI256)
	lipgloss.SetHasDarkBackground(true)
	save := func(name, s string) {
		if err := os.WriteFile(filepath.Join(dir, name+".ansi"), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
		fmt.Println("wrote", name)
	}
	const W = 150

	m := demoModel(W, 33)
	m.mode = modeTree
	m.cursor = 1
	save("tree", m.View())

	m = demoModel(100, 27) // narrow: tiles wrap 3+2, larger text for the social card
	m.mode = modeTree
	m.cursor = 1
	save("card", m.View())

	m = demoModel(W, 33)
	m.mode = modeApp
	m.open["aFirefox"] = true
	m.cursor = 1
	save("by-app", m.View())

	m = demoModel(W, 40)
	m.mode = modeFlame
	m.flSel = []int{0, 0}
	save("flame", m.View())

	m = demoModel(W, 44)
	m.tile = 2
	save("tile-ram", m.View())

	m = demoModel(W, 44)
	m.tile = 0
	save("tile-pressure", m.View())

	m = demoModel(W, 44)
	m.tile = 3
	save("tile-swap", m.View())

	m = demoModel(W, 50)
	m.mode = modeFlat
	m.detail, m.detailPID, m.cmdline = true, 3021, "/Users/dev/go/bin/gopls -mode=stdio"
	save("details", m.View())

	m = demoModel(W, 24)
	m.mode = modeFlat
	rows := m.rows()
	for i, r := range rows {
		if r.Proc != nil && r.Proc.Name == "WindowServer" {
			m.cursor = i
		}
	}
	m.conf = &confirm{action: "kill", procs: rows[m.cursor].Members}
	m.conf.worst, m.conf.flags = assessTargets(m.conf.procs, selfChain(m.snap))
	m.conf.typed = "ye"
	save("kill-warning", m.View())

	m = demoModel(W, 40)
	m.focus, m.focusTile = true, 1
	save("tile-focus", m.View())
}
