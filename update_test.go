package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUpdate(t *testing.T) {
	asWindows(t)
	if !newer("1.10.0", "1.9.9") || newer("1.3.0", "1.3.0") || newer("1.2.9", "1.3.0") {
		t.Fatal("version order")
	}
	if selfCheck() != checkOK {
		t.Fatal("self check")
	}
	d := t.TempDir()
	good := filepath.Join(d, "TI2TNS (1).exe")
	if out, err := exec.Command("go", "build", "-o", good, ".").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	b, _ := os.ReadFile(good)
	if n := len(markRe.FindAll(b, -1)); n != 1 || versionIn(b) != version {
		t.Fatal("version mark", n)
	}
	if findUpdate(d) != nil {
		t.Fatal("offered the same version")
	}
	next := "9" + strings.Repeat("9", len(version)-5) + ".9.9" // as long as the real one
	patched := markRe.ReplaceAll(b, []byte("TI2TNS-VERSION["+next+"]"))
	os.WriteFile(good, patched, 0o755)
	os.WriteFile(filepath.Join(d, "ti2tns-notes.exe"), []byte("hello"), 0o755)
	u := findUpdate(d, filepath.Join(d, "missing"))
	if u == nil || u.version != next {
		t.Fatal("not found")
	}
	exe := filepath.Join(t.TempDir(), "TI2TNS.exe")
	os.WriteFile(exe, []byte("old program"), 0o755)
	bad := *u
	bad.data = append([]byte{}, u.data[:len(u.data)/3]...)
	if err := bad.install(exe); err == nil {
		t.Fatal("damaged update accepted")
	}
	if now, _ := os.ReadFile(exe); string(now) != "old program" {
		t.Fatal("old program lost")
	}
	if err := u.install(exe); err != nil {
		t.Fatal(err)
	}
	if now, _ := os.ReadFile(exe); versionIn(now) != next {
		t.Fatal("not replaced")
	}
	cleanUp(exe)
	if l, _ := os.ReadDir(filepath.Dir(exe)); len(l) != 1 {
		t.Fatal("files left behind", l)
	}
}

func TestLeftovers(t *testing.T) {
	asWindows(t)
	d, home, other := t.TempDir(), t.TempDir(), t.TempDir()
	put := func(dir, name, ver string) string {
		f := filepath.Join(dir, name)
		text := "MZ something"
		if ver != "" {
			text += " TI2TNS-VERSION" + "[" + ver + "]"
		}
		os.WriteFile(f, []byte(text), 0o644)
		return f
	}
	exe := put(home, "NspireTools.exe", version)
	gone := []string{put(d, "NspireTools.exe", version), put(d, "NspireTools (1).exe", "2.10.0"), put(d, "nspiretools (12).exe", "2.0.0"), put(d, "TI2TNS.exe", "1.2.0"),
		put(d, "NspireTools - Copy.exe", "2.9.0"), put(home, "NspireTools (2).exe", "2.8.0"), put(other, "download.exe", version), put(d, "NspireTools-2.13.0.exe", "2.13.0"), put(d, "NspireTools-v2.12.0 (1).exe", "2.12.0")}
	keep := []string{exe, put(d, "NspireTools (3).exe", "99.0.0"), put(d, "NspireTools (4).exe", ""), put(d, "NspireTools-source.zip", "1.0.0"), put(d, "NspireToolsHelper.exe", "1.0.0"), put(d, "other.exe", "1.0.0"), put(other, "NspireTools.exe", "1.0.0")}
	l := leftovers(exe, gone[6], d, home, d)
	if len(l) != len(gone) {
		t.Fatal(l)
	}
	if left := throwAway(l); left != nil {
		t.Fatal(left)
	}
	for _, f := range gone {
		if _, err := os.Stat(f); err == nil {
			t.Error("still there", f)
		}
	}
	for _, f := range keep {
		if _, err := os.Stat(f); err != nil {
			t.Error("deleted", f)
		}
	}
	// the program in the Downloads folder itself is never touched
	if l = leftovers(exe, exe, home); len(l) != 0 {
		t.Fatal(l)
	}
	if blockedText(225) == "" || blockedText(5) == "" || blockedText(2) != "" || blocked(os.ErrNotExist) != "" {
		t.Fatal("reasons")
	}
}

func TestAfterUpdate(t *testing.T) {
	asWindows(t)
	for _, on := range []bool{true, false} {
		d, down := t.TempDir(), t.TempDir()
		t.Setenv("HOME", d)
		os.Mkdir(filepath.Join(d, "Downloads"), 0o755)
		f := filepath.Join(down, "new.exe")
		os.WriteFile(f, []byte("TI2TNS-VERSION"+"["+version+"]"), 0o644)
		t.Setenv("TI2TNS_UPDATED", "2.0.0")
		t.Setenv("TI2TNS_FILE", f)
		a, _ := testApp(960, 540)
		a.prefs.tidy, a.prefs.reopen = on, false
		a.begin(filepath.Join(d, "NspireTools.exe"), nil)
		for i := 0; i < 50; i++ {
			a.handle(input{})
			time.Sleep(2 * time.Millisecond)
		}
		_, err := os.Stat(f)
		if (err != nil) != on || on != strings.Contains(a.log.String(), "Deleted 1 old file") {
			t.Fatal(on, err, a.log.String())
		}
	}
}

// asWindows lets a test use the files of the Windows version.
func asWindows(t *testing.T) {
	sys = windows
	t.Cleanup(func() { sys = thisSystem() })
}
