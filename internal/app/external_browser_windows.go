//go:build windows

package app

import (
	"os/exec"
	"strings"

	"golang.org/x/sys/windows/registry"
)

// openBrowserWithNativeProfile opens raw in the user's default browser with
// the real profile folders when portable mode redirected the process
// environment. It reports false when no redirection is active (the caller
// then opens the link the usual way) or when the default browser cannot be
// resolved.
func openBrowserWithNativeProfile(raw string) bool {
	env, changed := userEnvWithNativeProfile()
	if !changed {
		return false
	}
	exe, args, ok := defaultBrowserCommand(raw)
	if !ok {
		return false
	}
	cmd := exec.Command(exe, args...)
	cmd.Env = env
	if err := cmd.Start(); err != nil {
		return false
	}
	go func() { _ = cmd.Wait() }()
	return true
}

// defaultBrowserCommand resolves the command line Windows uses for https
// links (UserChoice ProgId → HKCR\<ProgId>\shell\open\command) with %1
// replaced by raw.
func defaultBrowserCommand(raw string) (string, []string, bool) {
	const userChoice = `Software\Microsoft\Windows\Shell\Associations\UrlAssociations\https\UserChoice`
	k, err := registry.OpenKey(registry.CURRENT_USER, userChoice, registry.QUERY_VALUE)
	if err != nil {
		return "", nil, false
	}
	progID, _, err := k.GetStringValue("ProgId")
	_ = k.Close()
	if err != nil || strings.TrimSpace(progID) == "" {
		return "", nil, false
	}
	ck, err := registry.OpenKey(registry.CLASSES_ROOT, strings.TrimSpace(progID)+`\shell\open\command`, registry.QUERY_VALUE)
	if err != nil {
		return "", nil, false
	}
	command, _, err := ck.GetStringValue("")
	_ = ck.Close()
	if err != nil {
		return "", nil, false
	}
	parts := splitWindowsCommandLine(strings.ReplaceAll(command, "%1", raw))
	if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" {
		return "", nil, false
	}
	return parts[0], parts[1:], true
}

// splitWindowsCommandLine splits a registry command line into an executable
// and arguments, honouring double quotes.
func splitWindowsCommandLine(line string) []string {
	var out []string
	var b strings.Builder
	inQuote, has := false, false
	for i := 0; i < len(line); i++ {
		c := line[i]
		switch {
		case c == '"':
			inQuote = !inQuote
			has = true
		case (c == ' ' || c == '\t') && !inQuote:
			if has {
				out = append(out, b.String())
				b.Reset()
				has = false
			}
		default:
			b.WriteByte(c)
			has = true
		}
	}
	if has {
		out = append(out, b.String())
	}
	return out
}
