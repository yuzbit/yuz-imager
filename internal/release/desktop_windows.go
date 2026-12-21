package release

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// osVersion is the system version, like "Windows 11 (10.0.22631)". RtlGetVersion reports the real version, which
// GetVersionEx hides from programs without a matching manifest; Windows 11 still calls itself 10.0, from build 22000.
func osVersion() string {
	v := windows.RtlGetVersion()
	name := "Windows"
	switch {
	case v.MajorVersion == 10 && v.BuildNumber >= 22000:
		name = "Windows 11"
	case v.MajorVersion == 10:
		name = "Windows 10"
	}
	return fmt.Sprintf("%s (%d.%d.%d)", name, v.MajorVersion, v.MinorVersion, v.BuildNumber)
}

var (
	icu              = windows.NewLazySystemDLL("icu.dll")
	icuDefaultZoneID = icu.NewProc("ucal_getDefaultTimeZone")
)

// timezone is the IANA name, like "Asia/Shanghai". Windows names zones its own way ("China Standard Time"); the ICU
// that ships with Windows 10 1903 and later knows the IANA name. On older systems the Windows name is sent.
func timezone() string {
	if icuDefaultZoneID.Find() == nil {
		buf := make([]uint16, 128)
		var status int32
		n, _, _ := icuDefaultZoneID.Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&status)))
		if status <= 0 && int32(n) > 0 && int(n) < len(buf) {
			return windows.UTF16ToString(buf[:n])
		}
	}
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\TimeZoneInformation`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	s, _, _ := k.GetStringValue("TimeZoneKeyName")
	return s
}
