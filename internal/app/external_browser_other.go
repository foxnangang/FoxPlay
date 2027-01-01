//go:build !windows

package app

// openBrowserWithNativeProfile is only needed on Windows, where portable mode
// redirects the process environment inherited by the default browser.
func openBrowserWithNativeProfile(string) bool { return false }
