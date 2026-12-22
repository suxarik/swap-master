//go:build linux

package main

import "testing"

func TestRiskOfLinux(t *testing.T) {
	cases := []struct {
		p    Proc
		want int
	}{
		{Proc{PID: 1, Name: "systemd"}, riskCritical},
		{Proc{PID: 900, Name: "Xorg", User: "root"}, riskCritical},
		{Proc{PID: 901, Name: "sshd", User: "root"}, riskImportant},
		{Proc{PID: 902, Name: "thing", User: "me", Path: "/usr/lib/systemd/systemd-x"}, riskImportant},
		{Proc{PID: 903, Name: "firefox", User: "me", Path: "/usr/lib/firefox/firefox"}, riskNormal},
	}
	for _, c := range cases {
		if got := riskOf(c.p, nil).Level; got != c.want {
			t.Errorf("%s: risk %d, want %d", c.p.Name, got, c.want)
		}
	}
}
