//go:build darwin

package main

// critical lists processes whose death takes the session or the machine down.
var critical = map[string]string{
	"launchd":          "the init process; killing it crashes macOS",
	"kernel_task":      "the kernel itself",
	"WindowServer":     "draws every window; killing it logs you out and loses unsaved work",
	"loginwindow":      "your login session; killing it logs you out",
	"opendirectoryd":   "user and group lookups; killing it breaks logins and permissions",
	"configd":          "network configuration; killing it drops your connections",
	"securityd":        "keychain and code-signing checks",
	"trustd":           "certificate trust; HTTPS and app launches stop working",
	"diskarbitrationd": "mounts disks; killing it can break volumes",
	"fseventsd":        "file-system events used by Spotlight and Time Machine",
	"cfprefsd":         "preferences daemon; apps lose their settings until restarted",
	"notifyd":          "system notification bus",
	"distnoted":        "distributed notification bus",
	"logd":             "system logging",
	"powerd":           "power management; sleep and battery handling",
	"coreaudiod":       "all audio on the Mac",
	"UserEventAgent":   "system event agent",
	"hidd":             "keyboard and mouse input",
}

// important lists user-session services that are safe to restart but disruptive.
var important = map[string]string{
	"Finder":             "the desktop and file windows; it relaunches but closes your Finder windows",
	"Dock":               "the Dock and Mission Control; it relaunches with a flicker",
	"SystemUIServer":     "the menu bar extras; it relaunches",
	"ControlCenter":      "the Control Center menu bar item",
	"NotificationCenter": "notifications and widgets",
	"mds":                "Spotlight indexing",
	"mds_stores":         "Spotlight indexing",
	"WindowManager":      "Stage Manager and window management",
	"universalaccessd":   "accessibility services",
	"Spotlight":          "Spotlight search",
	"cloudd":             "iCloud sync",
	"bird":               "iCloud Drive sync",
}

var systemPrefixes = []string{"/System/", "/usr/libexec/", "/usr/sbin/", "/sbin/", "/Library/Apple/"}
