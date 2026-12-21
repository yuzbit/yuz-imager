package release

import (
	"os"
	"os/exec"
	"strings"
)

// Desktop is the platform this build is published under at the release center.
const Desktop = "macos"

// osVersion is the system version, like "macOS 15.2".
func osVersion() string {
	out, err := exec.Command("sw_vers", "-productVersion").Output()
	if err != nil {
		return ""
	}
	return "macOS " + strings.TrimSpace(string(out))
}

// timezone is the IANA name, like "America/New_York", from the /etc/localtime link.
func timezone() string {
	l, err := os.Readlink("/etc/localtime")
	if i := strings.Index(l, "zoneinfo/"); err == nil && i >= 0 {
		return l[i+len("zoneinfo/"):]
	}
	return ""
}
