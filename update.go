package main

// Updating in place: a newer TI2TNS.exe replaces the one that is running.

import (
	"context"
	"debug/pe"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const version = "2.15.0"

// Every build carries this text, so that an update file can be recognized without running it.
// The app was called TI2TNS up to 1.3.0; the mark keeps that name so that those versions accept newer ones.
var versionMark = "TI2TNS-VERSION[" + version + "]"

var markRe = regexp.MustCompile(`TI2TNS-VERSION\[(\d+\.\d+\.\d+)\]`)

const checkOK = 42 // exit code of "TI2TNS.exe --check"

// selfCheck is what a new copy runs before it may replace the old one.
func selfCheck() int {
	vars, err := parseTIFile(clibsGroup, "clibs.8xg")
	if err != nil || len(vars) == 0 || !nativeByUs(buildZehn(cePlayerBin, "T", []byte("T"))) || !nativeByUs(buildZehn(playerBin, "T", []byte("T"))) || compileC(exampleC, nil).program == nil || !drawsWell() {
		return 1
	}
	if lua, _ := buildLua("T", nil, map[string]TIVar{}, nil, screenAuto); !madeByUs(buildTNS(lua)) || versionIn([]byte(versionMark)) == "" {
		return 1
	}
	return checkOK
}

// drawsWell draws every page once.
func drawsWell() bool {
	a := newApp(nil)
	a.calc.bus = nil
	a.c = newCanvas(640, 360)
	for a.page = 0; a.page < pages; a.page++ {
		a.handle(input{})
	}
	return a.modal == nil
}

func versionIn(b []byte) string {
	if m := markRe.FindSubmatch(b); m != nil {
		return string(m[1])
	}
	return ""
}

// newer compares versions number by number: 1.10.0 is newer than 1.9.0.
func newer(a, b string) bool {
	x, y := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(x) && i < len(y); i++ {
		m, _ := strconv.Atoi(x[i])
		n, _ := strconv.Atoi(y[i])
		if m != n {
			return m > n
		}
	}
	return false
}

type update struct {
	path, version string
	data          []byte
}

func readUpdate(path string) (*update, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, errors.New("the file cannot be opened")
	}
	if st.Size() > 100<<20 {
		return nil, errors.New("this is not a NspireTools update")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("the file cannot be opened")
	}
	v := versionIn(b)
	if v == "" {
		return nil, errors.New("this is not a NspireTools update")
	}
	return &update{path, v, b}, nil
}

// findUpdate looks for the newest NspireTools*.exe that is newer than this one.
func findUpdate(dirs ...string) *update {
	var best *update
	for _, d := range dirs {
		list, _ := os.ReadDir(d)
		for _, e := range list {
			n := strings.ToLower(e.Name())
			if e.IsDir() || !(strings.HasPrefix(n, "ti2tns") || strings.HasPrefix(n, "nspiretools")) || !strings.HasSuffix(n, ".exe") {
				continue
			}
			u, err := readUpdate(filepath.Join(d, e.Name()))
			if err == nil && newer(u.version, version) && (best == nil || newer(u.version, best.version)) {
				best = u
			}
		}
	}
	return best
}

func beside(exe, tag string) string {
	return strings.TrimSuffix(exe, filepath.Ext(exe)) + tag + filepath.Ext(exe)
}

// install puts the update in the place of exe. If anything goes wrong the old program stays.
func (u *update) install(exe string) error {
	fresh, old := beside(exe, ".new"), beside(exe, ".old")
	if err := os.WriteFile(fresh, u.data, 0o755); err != nil {
		os.Remove(fresh)
		return fmt.Errorf("%s cannot be changed. Move NspireTools.exe to a folder of your own and try again.%s", filepath.Dir(exe), blocked(err))
	}
	if runtime.GOOS == "windows" {
		if f, err := pe.Open(fresh); err != nil {
			os.Remove(fresh)
			return errors.New("the update file is damaged. Download it again")
		} else {
			f.Close()
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, fresh, "--check")
	if err := cmd.Run(); cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != checkOK {
		os.Remove(fresh)
		if why := blocked(err); why != "" {
			return errors.New("nothing was changed." + why)
		}
		return errors.New("the new version did not start, so nothing was changed. The file may be damaged, or Windows or an antivirus program blocked it. Download it again")
	}
	os.Remove(old)
	if err := os.Rename(exe, old); err != nil {
		os.Remove(fresh)
		return fmt.Errorf("the old version could not be moved away: %v", err)
	}
	if err := os.Rename(fresh, exe); err != nil {
		if back := os.Rename(old, exe); back != nil {
			return fmt.Errorf("the new version could not be put in place. The old one is now called %s", filepath.Base(old))
		}
		os.Remove(fresh)
		return fmt.Errorf("the new version could not be put in place: %v", err)
	}
	return nil
}

// cleanUp deletes the previous version. It can take a moment to finish closing.
func cleanUp(exe string) {
	olds := []string{beside(exe, ".old"), filepath.Join(filepath.Dir(exe), "TI2TNS.old.exe")}
	for i := 0; i < 50 && len(olds) > 0; i++ {
		if err := os.Remove(olds[0]); err == nil || os.IsNotExist(err) {
			olds = olds[1:]
			continue
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// blocked explains errors that come from Windows' protection. It is empty for all others.
func blocked(err error) string {
	var no syscall.Errno
	if runtime.GOOS != "windows" || !errors.As(err, &no) {
		return ""
	}
	return blockedText(uint32(no))
}

func blockedText(no uint32) string {
	switch no {
	case 225, 226: // seen as a virus
		return " Microsoft Defender blocked the file. Windows Security, Protection history shows what it said."
	case 1260: // a policy
		return " A rule on this computer does not allow it. Whoever looks after the computer can change that."
	case 5: // no access
		return " Windows did not allow it. If Controlled folder access is on in Windows Security, NspireTools has to be allowed there, or pick another folder."
	}
	return ""
}

/* ---- old files after an update ---- */

var ourName = regexp.MustCompile(`(?i)^(nspiretools|ti2tns)( ?-? ?(copy|\(\d+\)|v?\d+(\.\d+)*))*\.exe$`)

// leftovers lists the downloaded files that are of no use after an update: copies of this app that are not newer
// than this version, in the given folders, and the file the update came from.
func leftovers(exe, from string, dirs ...string) (out []string) {
	seen := map[string]bool{strings.ToLower(filepath.Clean(exe)): true}
	me, _ := os.Stat(exe)
	add := func(f string) {
		k := strings.ToLower(filepath.Clean(f))
		st, err := os.Lstat(f)
		if seen[k] || err != nil || !st.Mode().IsRegular() || me != nil && os.SameFile(me, st) {
			return
		}
		seen[k] = true
		if u, err := readUpdate(f); err == nil && !newer(u.version, version) {
			out = append(out, f)
		}
	}
	if from != "" && strings.EqualFold(filepath.Ext(from), ".exe") {
		add(from)
	}
	for _, d := range dirs {
		l, _ := os.ReadDir(d)
		for _, e := range l {
			if ourName.MatchString(e.Name()) {
				add(filepath.Join(d, e.Name()))
			}
		}
	}
	return
}

// throwAway deletes files, trying for a while, because a scanner may still be looking at them.
func throwAway(files []string) (left []string) {
	for _, f := range files {
		err := error(nil)
		for i := 0; i < 15; i++ {
			if err = os.Remove(f); err == nil || os.IsNotExist(err) {
				err = nil
				break
			}
			time.Sleep(200 * time.Millisecond)
		}
		if err != nil {
			left = append(left, f)
		}
	}
	return
}
