//go:build darwin

package main

import "testing"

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
