//go:build linux

package main

// critical lists processes whose death takes the session or the machine down.
var critical = map[string]string{
	"systemd":         "the init process; killing it crashes the system",
	"init":            "the init process; killing it crashes the system",
	"kthreadd":        "the parent of all kernel threads",
	"systemd-journal": "system logging",
	"systemd-logind":  "login sessions; killing it logs everybody out",
	"systemd-udevd":   "device management",
	"dbus-daemon":     "the system and session message bus; most desktop apps depend on it",
	"dbus-broker":     "the system and session message bus; most desktop apps depend on it",
	"Xorg":            "the X display server; killing it logs you out and loses unsaved work",
	"Xwayland":        "X11 apps on Wayland",
	"gnome-shell":     "the GNOME desktop; killing it logs you out",
	"kwin_wayland":    "the KDE compositor; killing it logs you out",
	"kwin_x11":        "the KDE window manager",
	"sway":            "the Wayland compositor; killing it logs you out",
	"Hyprland":        "the Wayland compositor; killing it logs you out",
	"gdm":             "the display manager",
	"sddm":            "the display manager",
	"lightdm":         "the display manager",
	"login":           "your login session",
	"NetworkManager":  "network configuration; killing it drops your connections",
	"polkitd":         "privilege checks for desktop actions",
	"udisksd":         "disk mounting",
}

// important lists services that are safe to restart but disruptive.
var important = map[string]string{
	"sshd":              "the SSH server; new logins stop, existing sessions usually survive",
	"dockerd":           "Docker; every container stops",
	"containerd":        "the container runtime; containers stop",
	"cron":              "scheduled jobs",
	"crond":             "scheduled jobs",
	"pipewire":          "audio and screen sharing",
	"pulseaudio":        "audio",
	"wireplumber":       "audio routing",
	"gnome-session":     "your desktop session",
	"plasmashell":       "the KDE desktop shell; it restarts",
	"tmux":              "your terminal multiplexer: every pane in it ends",
	"screen":            "your terminal multiplexer: every window in it ends",
	"systemd-resolved":  "DNS lookups",
	"systemd-timesyncd": "time sync",
	"rsyslogd":          "system logging",
	"ModemManager":      "mobile broadband",
	"bluetoothd":        "Bluetooth",
	"avahi-daemon":      "network discovery",
	"cupsd":             "printing",
	"snapd":             "snap packages",
	"flatpak-portal":    "flatpak desktop integration",
}

var systemPrefixes = []string{"/usr/lib/systemd/", "/lib/systemd/", "/usr/sbin/", "/sbin/", "/usr/libexec/"}
