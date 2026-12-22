package main

import "strings"

const histMax = 120 // samples kept: about six minutes at one sample every ~3 s

var sparkRunes = []rune("▁▂▃▄▅▆▇█")

// sparkline draws the newest `width` values right-aligned (newest on the right).
// Values are scaled to max, so a flat series stays flat instead of looking busy.
func sparkline(vals []float64, width int, max float64) string {
	if width <= 0 {
		return ""
	}
	if len(vals) > width {
		vals = vals[len(vals)-width:]
	}
	var b strings.Builder
	b.WriteString(strings.Repeat(" ", width-len(vals)))
	for _, v := range vals {
		i := 0
		if max > 0 && v > 0 {
			i = int(v / max * float64(len(sparkRunes)-1))
		}
		if i < 0 {
			i = 0
		}
		if i >= len(sparkRunes) {
			i = len(sparkRunes) - 1
		}
		b.WriteRune(sparkRunes[i])
	}
	return b.String()
}

func peak(vals []float64, floor float64) float64 {
	m := floor
	for _, v := range vals {
		if v > m {
			m = v
		}
	}
	return m
}
