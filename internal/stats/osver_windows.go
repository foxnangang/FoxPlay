//go:build windows

package stats

import (
	"strings"

	"golang.org/x/sys/windows/registry"
)

// osMajor reports the Windows marketing version (10 or 11) from the build
// number, which is not personally identifying.
func osMajor() string {
	k, err := registry.OpenKey(registry.LOCAL_MACHINE, `SOFTWARE\Microsoft\Windows NT\CurrentVersion`, registry.QUERY_VALUE)
	if err != nil {
		return "windows"
	}
	defer k.Close()
	build, _, err := k.GetStringValue("CurrentBuildNumber")
	if err != nil {
		return "windows"
	}
	if len(build) >= 5 && build >= "22000" {
		return "11"
	}
	return "10"
}

// localeTag reports the Windows display locale (e.g. zh-CN).
func localeTag() string {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Control Panel\International`, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	name, _, err := k.GetStringValue("LocaleName")
	if err != nil {
		return ""
	}
	if !strings.Contains(name, "-") && !strings.Contains(name, "_") {
		return ""
	}
	return normalizeLocale(name)
}
