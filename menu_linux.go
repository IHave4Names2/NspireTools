package main

// The entry in the desktop's list of programs.

import (
	"os"
	"path/filepath"
	"strings"
)

func dataHome() string {
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local", "share")
}

func menuFile() string { return filepath.Join(dataHome(), "applications", "nspiretools.desktop") }

// menuText is the entry. In Exec, some characters need protection, and a % counts twice.
func menuText(exe string) string {
	q := strings.NewReplacer(`\`, `\\\\`, `"`, `\\"`, "`", "\\\\`", "$", `\\$`, "%", "%%").Replace(exe)
	return "[Desktop Entry]\nType=Application\nName=NspireTools\nComment=Programs and games for the TI-Nspire CX II\n" +
		"Exec=\"" + q + "\" %F\nIcon=nspiretools\nTerminal=false\nCategories=Development;Utility;\nStartupWMClass=NspireTools\n"
}

func inMenu(exe string) bool {
	b, err := os.ReadFile(menuFile())
	return err == nil && string(b) == menuText(exe)
}

func setMenu(exe string, on bool) error {
	icon := filepath.Join(dataHome(), "icons", "hicolor", "256x256", "apps", "nspiretools.png")
	if !on {
		os.Remove(icon)
		return os.Remove(menuFile())
	}
	for f, b := range map[string][]byte{icon: iconPNG(256), menuFile(): []byte(menuText(exe))} {
		if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(f, b, 0o644); err != nil {
			return err
		}
	}
	return nil
}
