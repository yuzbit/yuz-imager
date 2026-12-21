//go:build !darwin && !windows

package release

// Desktop is the platform this build would be published under; no such build is published yet.
const Desktop = "linux"

func osVersion() string { return "" }

func timezone() string { return "" }
