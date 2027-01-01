package main

// The Ndless SDK tab of the Write page: GCC, and projects of several files. The work itself is in sdk.go.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type sdkView struct {
	open    bool   // instead of the editor
	folder  string // where the user said GCC is
	tc      *toolchain
	looked  bool
	looking bool
	zip     string // the toolchain's .zip in Downloads
	busy    string
	cancel  context.CancelFunc

	proj   string // the open project
	name   string
	files  []string // of it that can be edited
	read   bool
	at     int
	top    int
	made   []string        // the finished .tns
	agreed map[string]bool // commands of other programs the user allowed
	msg    note
	peeked time.Time
}

func (v *sdkView) stop() {
	if v.cancel != nil {
		v.cancel()
	}
}

// bigDir is for the compiler and the libraries: hundreds of megabytes that should not wander with a Windows profile.
func (a *app) bigDir() string {
	if a.settings == "" {
		return filepath.Join(os.TempDir(), "NspireTools")
	}
	d := filepath.Dir(a.settings)
	if c, err := os.UserConfigDir(); err == nil && samePath(filepath.Dir(d), c) {
		if l, err := os.UserCacheDir(); err == nil {
			return filepath.Join(l, "NspireTools")
		}
	}
	return d
}

func (a *app) showSDK() {
	a.setPage(1)
	a.mine.open, a.sdk.open, a.test.open = false, true, false
	a.sdk.read = false
	a.focus = a.home()
	if a.sdk.tc == nil {
		a.lookGCC()
	}
}

// lookGCC searches in the background: asking a compiler for its version takes a moment.
func (a *app) lookGCC() {
	v := &a.sdk
	if v.looking {
		return
	}
	v.looking = true
	chosen, own := v.folder, filepath.Join(a.bigDir(), "gcc")
	go func() {
		tc, z := findGCC(chosen, own), findGCCZip(downloads())
		a.post(func() { v.tc, v.zip, v.looked, v.looking = tc, z, true, false })
	}()
}

/* ---- building ---- */

var includeRe = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*include[ \t]*<`)

// wantsGCC: C++ and assembly always, C when it includes files that only GCC has or when the user wants it so.
func (a *app) wantsGCC(l language, text string) bool {
	switch l {
	case langCpp, langAsm:
		return true
	case langC:
		if a.sdk.looked && a.sdk.tc == nil { // the small compiler explains what it does not know
			return false
		}
		return a.prefs.gccC || includeRe.MatchString(text)
	}
	return false
}

func (a *app) inProject(f string) bool {
	if a.sdk.proj == "" || f == "" {
		return false
	}
	r, err := filepath.Rel(a.sdk.proj, f)
	return err == nil && filepath.IsLocal(r)
}

type gccWork struct {
	jobs    []*sdkJob
	plan    *planner // of a project with a Makefile
	others  bool     // the user agreed to run other programs
	name    string   // of the .tns
	folder  string
	extra   []note
	self    string // file with the editor's text; its messages count as the editor's
	fail    func(why note)
	done    func(paths []string)
	missing func() // no GCC
}

// runGCC builds in the background and shows how far it is.
func (a *app) runGCC(w gccWork) {
	v := &a.sdk
	if v.busy != "" {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.busy, v.cancel = "Starting GCC...", cancel
	chosen, base, tc := v.folder, a.bigDir(), v.tc
	say := func(s string) {
		a.post(func() {
			if v.busy != "" {
				v.busy = s
				a.msgs.set(note{text: s})
			}
		})
	}
	say(v.busy)
	go func() {
		var after func()
		func() {
			defer func() {
				if r := recover(); r != nil {
					after = func() { w.fail(note{text: fmt.Sprintf("Something went wrong in the app: %v", r), kind: 2}) }
				}
			}()
			if tc == nil {
				if tc = findGCC(chosen, filepath.Join(base, "gcc")); tc == nil {
					z := findGCCZip(downloads())
					after = func() { v.looked, v.zip = true, z; a.msgs.set(); w.missing() }
					return
				}
			}
			s, err := openSDK(tc, filepath.Join(base, "sdk"))
			start := time.Now()
			if err == nil && w.plan != nil {
				err = w.plan.do(ctx, w.others, say)
			}
			var res []*sdkResult
			dir := ""
			for _, j := range w.jobs {
				dir = j.dir
				if err != nil {
					break
				}
				say2 := say
				if len(w.jobs) > 1 {
					say2 = func(t string) { say(j.name + ": " + t) }
				}
				var r *sdkResult
				r, err = s.build(ctx, j, say2)
				res = append(res, r)
			}
			took := time.Since(start)
			after = func() {
				v.tc, v.looked = tc, true
				lines := append([]note{}, w.extra...)
				if w.plan != nil {
					for _, n := range w.plan.notes {
						if !hasNote(lines, n) {
							lines = append(lines, note{text: n, kind: 3})
						}
					}
				}
				for _, r := range res {
					for _, n := range r.notes {
						if len(lines) > 300 {
							break
						}
						k := byte(3)
						if n.fatal {
							k = 2
						}
						f := n.file
						if w.self != "" && samePath(f, w.self) {
							f, n.file = "", ""
						}
						l := note{n.line(dir), k, n.srcNote.line, f}
						if n.fatal { // what stops the program comes first
							at := 0
							for at < len(lines) && lines[at].kind == 2 {
								at++
							}
							lines = append(lines[:at:at], append([]note{l}, lines[at:]...)...)
						} else if len(res) == 1 || !hasNote(lines, l.text) {
							lines = append(lines, l)
						}
					}
				}
				if err != nil {
					why := err.Error()
					if errors.Is(err, context.Canceled) {
						why, lines = "stopped", nil
					} else if w.plan != nil && len(w.plan.missing) > 0 {
						lines = append(lines, note{text: "No rule makes " + strings.Join(w.plan.missing[:min(6, len(w.plan.missing))], ", ") + ", and it is not there.", kind: 3})
					}
					if len(lines) == 0 || lines[0].kind != 2 {
						lines = append([]note{{text: strings.ToUpper(why[:1]) + why[1:] + "." + blocked(err), kind: 2}}, lines...)
					}
					a.msgs.set(lines...)
					w.fail(lines[0])
					return
				}
				var paths []string
				var head []note
				total := 0
				for i, r := range res {
					j := w.jobs[i]
					folder, name := w.folder, w.name
					if w.plan != nil {
						if name = j.name; folder == "" {
							folder = j.folder
						}
					}
					if j.onlyLib {
						head = append(head, note{text: "OK  " + filepath.Join(j.folder, j.libs[0].name) + ", a library", kind: 1})
						continue
					}
					for _, u := range r.used {
						if t := "This program contains " + u + " (GNU LGPL). When you give it to others, say so and give the source with it."; !hasNote(lines, t) {
							lines = append(lines, note{text: t, kind: 4})
						}
					}
					os.MkdirAll(folder, 0o755)
					path, l, ok := a.finishBuild(name, folder, r.tns, nil)
					if !ok {
						a.msgs.set(l...)
						w.fail(l[0])
						return
					}
					paths, total = append(paths, path), total+len(r.tns)
					head = append(head, note{text: "OK  " + path, kind: 1})
				}
				t := fmt.Sprintf("Built with GCC %s in %.1f seconds.", tc.version, took.Seconds())
				if len(paths) > 0 {
					t = fmt.Sprintf("%s, built with GCC %s in %.1f seconds. Press Send to put it on the calculator. It needs Ndless.", size(uint64(total)), tc.version, took.Seconds())
				}
				a.msgs.set(append(append(head, note{text: t}), lines...)...)
				w.done(paths)
			}
		}()
		a.post(func() { v.busy, v.cancel = "", nil; cancel(); after() })
	}()
}

func hasNote(l []note, t string) bool {
	for _, n := range l {
		if n.text == t {
			return true
		}
	}
	return false
}

func (a *app) needGCC() {
	a.msgs.set(note{text: "This needs GCC, which is not on this computer yet. The Ndless SDK tab shows how to get it.", kind: 2})
	a.finished(false, "")
	a.ask("GCC is needed", "C++, assembly and programs with #include <...> are built by GCC, the same compiler the Ndless SDK uses. It is free, but too big to be inside of NspireTools.\n\nThe Ndless SDK tab sets it up in three steps.", []string{"Set it up", "Close"}, func(n int) {
		if n == 0 {
			a.showSDK()
		}
	})
}

// compileGCC builds the one program in the editor.
func (a *app) compileGCC() {
	name, text, lang := a.programName(), a.code.String(), a.lang
	w, err := a.oneFile(a.srcFile, name, text, lang)
	if err != nil {
		a.msgs.set(note{text: "The program could not be written to a work folder." + blocked(err), kind: 2})
		return
	}
	w.folder = a.target()
	src := a.srcFile
	w.fail = func(why note) {
		a.test.next = false
		a.finished(false, "")
		if why.line > 0 && why.file == "" {
			a.code.goTo(why.line)
			a.focus = "code"
		}
	}
	w.missing = func() {
		if lang == langC { // it may well work without
			a.msgs.set(note{text: "Compiling..."})
			a.task = a.compileNow
			return
		}
		a.needGCC()
	}
	w.done = func(paths []string) {
		path := paths[0]
		a.code.mark = 0
		a.codeMade, a.codeFile = filepath.Dir(path), path
		if text != *examples[lang] {
			a.remember(src, path, text, lang, name)
		}
		if !a.tested(path, "code") {
			a.finished(true, a.codeMade)
		}
	}
	a.runGCC(w)
}

// oneFile describes a program of one file. Text that was never saved is put into a work folder.
func (a *app) oneFile(src, name, text string, lang language) (gccWork, error) {
	work := filepath.Join(a.bigDir(), "sdk", "work")
	dir, file := filepath.Dir(src), src
	if src == "" {
		dir = filepath.Join(work, "unsaved")
		file = filepath.Join(dir, "program"+langExt[lang])
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return gccWork{}, err
		}
		if old, err := os.ReadFile(file); err != nil || string(old) != text+"\n" {
			if err := os.WriteFile(file, []byte(text+"\n"), 0o644); err != nil {
				return gccWork{}, err
			}
		}
	}
	j := &sdkJob{dir: dir, work: work, sources: []string{file}, name: name, flags: []string{"-O2", "-marm", "-Wall", "-Wno-unknown-pragmas"}, easy: lang == langC && !includeRe.MatchString(text)}
	if m := authorRe.FindStringSubmatch(text); m != nil {
		j.pack.author = m[1]
	}
	for _, m := range ldRe.FindAllStringSubmatch(text, -1) {
		j.ld = append(j.ld, safeFlags(words(m[1]))...)
	}
	return gccWork{jobs: []*sdkJob{j}, name: name, self: file}, nil
}

// #pragma link "-Wl,--nspireio" gives a program of one file options for the linker.
var ldRe = regexp.MustCompile(`(?m)^[ \t]*#[ \t]*pragma[ \t]+link[ \t]+"([^"\n]+)"`)

func (a *app) buildProject() {
	v := &a.sdk
	if v.busy != "" {
		v.stop()
		return
	}
	if v.proj == "" {
		return
	}
	if a.inProject(a.srcFile) && a.code.changed() {
		a.save(false, a.buildProject)
		return
	}
	dir := v.proj
	bad := func(lines []note, why string) {
		a.msgs.set(append([]note{{text: "The project cannot be built: " + why + ".", kind: 2}}, lines...)...)
		v.msg = note{text: "Not built: " + why + ".", kind: 2}
		a.finished(false, "")
	}
	w, err := projectWork(dir, filepath.Join(a.bigDir(), "sdk", "work"))
	if err != nil {
		bad(w.extra, err.Error())
		return
	}
	run, err := w.plan.ask()
	if err != nil {
		bad(w.extra, err.Error())
		return
	}
	if len(run) > 0 { // like make would, but only after a yes
		id, text := dir, ""
		for i, s := range run {
			id += "\n" + s.String()
			if i < 5 {
				text += "\n  " + fit(s.String(), 90, false)
			}
		}
		if len(run) > 5 {
			text += fmt.Sprintf("\n  and %d more", len(run)-5)
		}
		if w.others = true; !v.agreed[id] {
			a.ask("Run the project's own programs?", "This Makefile uses other programs to make some of its files:\n"+text+"\n\nThey can do anything on this computer that you can. Only go on if you trust the project.", []string{"Run them", "Cancel"}, func(n int) {
				if n != 0 {
					v.msg = note{text: "Not built.", kind: 3}
					return
				}
				if v.agreed == nil {
					v.agreed = map[string]bool{}
				}
				v.agreed[id] = true
				a.buildPlan(dir, w)
			})
			return
		}
	}
	a.buildPlan(dir, w)
}

func (a *app) buildPlan(dir string, w gccWork) {
	v := &a.sdk
	w.folder = a.outDir
	v.name, v.msg = w.name, note{}
	w.fail = func(why note) {
		v.msg = note{text: "Not built. Click a message to go to the place.", kind: 2}
		a.test.next = false
		a.finished(false, "")
		if !v.open && why.line > 0 && samePath(why.file, a.srcFile) {
			a.code.goTo(why.line)
			a.focus = "code"
		}
	}
	w.missing = a.needGCC
	w.done = func(paths []string) {
		v.made, v.read = paths, false
		a.code.mark = 0
		if len(paths) == 0 {
			v.msg = note{text: "Built the library.", kind: 1}
			a.test.next = false
			a.finished(true, dir)
			return
		}
		v.msg = note{text: "Built " + filepath.Base(paths[0]) + ".", kind: 1}
		if len(paths) > 1 {
			v.msg.text = "Built " + plural(len(paths), "program") + "."
		}
		a.codeMade, a.codeFile = filepath.Dir(paths[0]), paths[0]
		a.remember(projectMark(dir), paths[0], "", langProject, w.name)
		if !a.tested(paths[0], "sdk") {
			a.finished(true, a.codeMade)
		}
	}
	a.runGCC(w)
}

func projectWork(dir, base string) (gccWork, error) {
	p, jobs, err := planProject(dir)
	w := gccWork{jobs: jobs, plan: p}
	for _, n := range p.notes {
		w.extra = append(w.extra, note{text: n, kind: 3})
	}
	if err != nil {
		return w, err
	}
	for _, j := range jobs {
		j.work = filepath.Join(base, strings.TrimSuffix(objName(dir), ".o"))
		if j.folder == "" {
			j.folder = dir
		}
	}
	w.name = jobs[0].name
	return w, nil
}

// projectMark is the file that stands for a project on the list of My games.
func projectMark(dir string) string {
	for _, n := range []string{"Makefile", "makefile", "GNUmakefile"} {
		if isFile(filepath.Join(dir, n)) {
			return filepath.Join(dir, n)
		}
	}
	for _, f := range projectFiles(dir) {
		if sourceKind(f) != "" {
			return filepath.Join(dir, filepath.FromSlash(f))
		}
	}
	return filepath.Join(dir, "Makefile")
}

func newestSource(dir string) (t time.Time) {
	for _, f := range projectFiles(dir) {
		if l := langOf(f); sourceKind(f) != "" || l == langCpp || strings.HasSuffix(f, ".h") {
			if st, err := os.Stat(filepath.Join(dir, filepath.FromSlash(f))); err == nil && st.ModTime().After(t) {
				t = st.ModTime()
			}
		}
	}
	return
}

// mineGCC compiles a changed program of My games again and then goes on with sending.
func (a *app) mineGCC(g *myGame, text, folder string) {
	v := &a.mine
	if a.sdk.busy != "" {
		v.msg = note{text: "GCC is still building. Try again when it is finished.", kind: 3}
		return
	}
	var w gccWork
	var err error
	if g.lang == langProject {
		w, err = projectWork(filepath.Dir(g.src), filepath.Join(a.bigDir(), "sdk", "work"))
	} else {
		src := g.src
		if g.auto {
			src = ""
		}
		w, err = a.oneFile(src, g.name, text, g.lang)
	}
	if err != nil {
		v.msg = note{text: g.name + ": " + err.Error() + ".", kind: 2}
		return
	}
	if w.plan != nil {
		if run, err := w.plan.ask(); err != nil || len(run) > 0 {
			v.msg = note{text: g.name + " needs other programs to be built. Press Edit, then Build.", kind: 3}
			return
		}
	}
	w.folder = folder
	w.fail = func(why note) {
		v.msg = note{text: g.name + ": " + why.text + "  Press Edit, then F5.", kind: 2}
	}
	w.missing = a.needGCC
	w.done = func(paths []string) {
		if len(paths) == 0 {
			return
		}
		g.tns, g.when = paths[0], time.Now().Unix()
		v.msg, v.looked = note{}, time.Time{}
		a.storeMine()
		a.lookMine()
		a.sendMine()
	}
	v.msg = note{text: "Building " + g.name + " again...", kind: 0}
	a.runGCC(w)
}

// goToNote opens the place a message is about.
func (a *app) goToNote(n note) {
	if n.file == "" || samePath(n.file, a.srcFile) {
		a.mine.open, a.sdk.open, a.test.open = false, false, false
		a.code.goTo(n.line)
		a.focus = "code"
		return
	}
	keep := a.msgs
	a.openThen(n.file, func() {
		a.msgs = keep
		a.code.goTo(n.line)
		a.focus = "code"
	})
}

// fileText is the text the way the file should have it. Files with Unix line ends keep them, and the rules of a
// Makefile start with a tab, which the editor shows as spaces.
func fileText(name, text string) []byte {
	if b := strings.ToLower(filepath.Base(name)); b == "makefile" || b == "gnumakefile" || strings.HasSuffix(b, ".mk") {
		l := strings.Split(text, "\n")
		for i, s := range l {
			if t := strings.TrimLeft(s, " "); t != "" && len(t) < len(s) {
				l[i] = "\t" + t
			}
		}
		return []byte(strings.Join(l, "\n"))
	}
	if old, err := os.ReadFile(name); err == nil && strings.Contains(string(old), "\n") && !strings.Contains(string(old), "\r") {
		return []byte(text)
	}
	return []byte(strings.ReplaceAll(text, "\n", "\r\n"))
}

/* ---- projects ---- */

func (a *app) openProject(dir string) {
	v := &a.sdk
	found := false
	l := projectFiles(dir)
	for _, f := range l {
		found = found || sourceKind(f) != ""
	}
	a.showSDK()
	if !found {
		v.msg = note{text: "There are no .c, .cpp or .S files in " + dir + ".", kind: 3}
		return
	}
	if len(l) >= maxProject {
		v.msg = note{text: "This folder has too many files for a project. Choose the folder with the Makefile.", kind: 3}
		return
	}
	v.proj, v.read, v.made, v.at, v.top, v.msg = dir, false, nil, 0, 0, note{}
	a.store()
}

func editable(f string) bool {
	b := strings.ToLower(filepath.Base(f))
	if b == "makefile" || b == "gnumakefile" || strings.HasPrefix(b, "readme") || strings.HasPrefix(b, "license") {
		return true
	}
	switch strings.ToLower(filepath.Ext(b)) {
	case ".c", ".h", ".cpp", ".cc", ".cxx", ".hpp", ".hh", ".hxx", ".ipp", ".s", ".inc", ".asm", ".mk", ".txt", ".md", ".ld", ".ini", ".cfg", ".csv", ".json", ".lua", ".py":
		return true
	}
	return false
}

func (a *app) readProject() {
	v := &a.sdk
	if v.read {
		return
	}
	v.read, v.files = true, nil
	if v.proj == "" {
		return
	}
	for _, f := range projectFiles(v.proj) {
		if editable(f) {
			v.files = append(v.files, f)
		}
	}
	v.name = filepath.Base(v.proj)
	if w, err := projectWork(v.proj, ""); err == nil {
		v.name = w.name
		if v.made == nil {
			for _, j := range w.jobs {
				if p := filepath.Join(j.folder, j.name+".tns"); isFile(p) {
					v.made = append(v.made, p)
				}
			}
		}
	}
	v.at = max(0, min(v.at, len(v.files)-1))
}

type starter struct{ id, title, what string }

var starters = []starter{
	{"cpp", "New C++ project", "the easy functions, classes and the C++ library"},
	{"c", "New C project", "the easy functions and everything of the Ndless SDK"},
	{"sdl", "New SDL project", "pictures and keys with nSDL"},
	{"helloworld-cpp", "Sample: text screen", "printf on the screen, with nspire-io"},
	{"particles", "Sample: particles", "several files, writes to the screen directly"},
	{"ngc", "Sample: ngc", "drawing with the calculator's own functions"},
	{"dialog", "Sample: dialogs", "windows like the calculator's own"},
	{"newlib-c++", "Sample: C++ library", "iostream, string and files"},
	{"colors", "Sample: colors", "the smallest one"},
}

const sdlMain = `#include <os.h>
#include <SDL/SDL.h>

int main(void) {
    SDL_Surface *screen;
    nSDL_Font *font;
    SDL_Rect box = {0, 100, 40, 40};
    SDL_Event e;
    int step = 2, run = 1;

    SDL_Init(SDL_INIT_VIDEO);
    screen = SDL_SetVideoMode(320, 240, 16, SDL_SWSURFACE);
    font = nSDL_LoadFont(NSDL_FONT_THIN, 255, 255, 255);
    while (run) {
        while (SDL_PollEvent(&e))
            if (e.type == SDL_KEYDOWN) run = 0;
        SDL_FillRect(screen, NULL, SDL_MapRGB(screen->format, 20, 30, 60));
        SDL_FillRect(screen, &box, SDL_MapRGB(screen->format, 250, 180, 40));
        nSDL_DrawString(screen, font, 10, 10, "Any key stops");
        SDL_Flip(screen);
        box.x += step;
        if (box.x <= 0 || box.x >= 280) step = -step;
        SDL_Delay(16);
    }
    nSDL_FreeFont(font);
    SDL_Quit();
    return 0;
}
`

func (a *app) projectsDir() string {
	if home, err := os.UserHomeDir(); err == nil {
		d := filepath.Join(home, "Documents")
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			return filepath.Join(d, "Nspire projects")
		}
		return filepath.Join(home, "Nspire projects")
	}
	return "Nspire projects"
}

func (a *app) startProject(s starter) {
	make := func(name string, files map[string]string) {
		dir := filepath.Join(a.projectsDir(), name)
		for n := 2; ; n++ {
			if _, err := os.Stat(dir); err != nil {
				break
			}
			dir = filepath.Join(a.projectsDir(), fmt.Sprintf("%s %d", name, n))
		}
		if err := makeProject(dir, filepath.Base(dir), files); err != nil {
			a.sdk.msg = note{text: "The project could not be made: " + err.Error() + "." + blocked(err), kind: 2}
			return
		}
		a.openProject(dir)
		a.sdk.msg = note{text: "The project is in " + dir, kind: 1}
		for i := range a.sdk.files {
			if sourceKind(a.sdk.files[i]) != "" {
				a.sdk.at = i
			}
		}
	}
	if strings.HasPrefix(s.title, "Sample") {
		files, err := sampleFiles(s.id)
		if err != nil {
			a.sdk.msg = note{text: "The sample cannot be read.", kind: 2}
			return
		}
		make(s.id, files)
		return
	}
	a.askName(s.title, "Its name. The folder goes into "+a.projectsDir()+".", "", "Make", func(n string) {
		if n = strings.TrimSpace(asciiOnly(n)); n == "" {
			n = "game"
		}
		switch s.id {
		case "cpp":
			make(n, map[string]string{"main.cpp": strings.ReplaceAll(exampleCpp, "\r", "")})
		case "c":
			make(n, map[string]string{"main.c": "#include <nspiretools.h>\n#include \"player.h\"\n\nint main(void) {\n    Player p = {160, 120, 12, ORANGE};\n\n    while (!key(ESC)) {\n        player_move(&p);\n        clear(NAVY);\n        player_draw(&p);\n        text(5, 5, \"Arrows move, Esc stops\", WHITE);\n        frame(16);\n    }\n    return 0;\n}\n",
				"player.h": "#ifndef PLAYER_H\n#define PLAYER_H\n\ntypedef struct {\n    double x, y;\n    int size, color;\n} Player;\n\nvoid player_move(Player *p);\nvoid player_draw(const Player *p);\n\n#endif\n",
				"player.c": "#include <nspiretools.h>\n#include \"player.h\"\n\nvoid player_move(Player *p) {\n    if (key(LEFT))  p->x -= 2.5;\n    if (key(RIGHT)) p->x += 2.5;\n    if (key(UP))    p->y -= 2.5;\n    if (key(DOWN))  p->y += 2.5;\n    p->x = fmin(fmax(p->x, p->size), WIDTH - p->size);\n    p->y = fmin(fmax(p->y, p->size), HEIGHT - p->size);\n}\n\nvoid player_draw(const Player *p) {\n    disc((int)p->x, (int)p->y, p->size, p->color);\n}\n"})
		case "sdl":
			make(n, map[string]string{"main.c": sdlMain})
		}
	})
}

/* ---- how it looks ---- */

func (a *app) sdkPage(r rect4) {
	c, l, v := a.c, a.l, &a.sdk
	a.readProject()
	side := max(176, min(230, r.w*32/100))
	logH := max(62, r.h*26/100)
	list := rect4{r.x, r.y, r.w - side - 9, r.h - logH - 9 - 12}
	title := "Start a project"
	if v.proj != "" {
		title = "Project: " + v.name
	}
	in := a.panel(list, title)
	rows := rect4{in.x, in.y, in.w - 7, in.h}
	rowH, n := 24, len(starters)
	if v.proj != "" {
		rowH, n = 13, len(v.files)
	}
	seen := max(1, rows.h/rowH)
	pick := func(i int) {
		if v.proj == "" {
			a.startProject(starters[i])
		} else if i < len(v.files) {
			f := filepath.Join(v.proj, filepath.FromSlash(v.files[i]))
			if samePath(f, a.srcFile) { // it is open already, perhaps with changes
				a.mine.open, a.sdk.open, a.test.open = false, false, false
				a.focus = "code"
				return
			}
			a.openSource(f)
		}
	}
	if a.live() {
		a.order = append(a.order, "sdkfiles")
	}
	v.at = max(0, min(v.at, n-1))
	a.wheel(rows, &v.top)
	if a.focus == "sdkfiles" && a.live() && n > 0 {
		switch k := a.in.key; k {
		case keyUp, keyDown:
			a.in.key = 0
			v.at = max(0, min(n-1, v.at+map[int]int{keyUp: -1, keyDown: 1}[k]))
			v.top = min(max(v.top, v.at-seen+1), v.at)
		case keyEnter:
			a.in.key = 0
			a.do(func() { pick(v.at) })
		}
	}
	v.top = a.scroll("sdkbar", rect4{rows.x + rows.w, rows.y, 7, rows.h}, v.top, n, seen)
	c.within(rows, func() {
		for i := v.top; i <= v.top+seen && i < n; i++ {
			line := rect4{rows.x, rows.y + (i-v.top)*rowH, rows.w, rowH}
			col, dim := l.text, l.dim
			if i == v.at {
				c.fill(line.x, line.y, line.w, line.h, l.sel)
				col, dim = l.selText, l.selText
			} else if a.over(line) {
				c.fill(line.x, line.y, line.w, line.h, l.curLine)
			}
			if v.proj == "" {
				c.text(line.x+8, line.y+4, starters[i].title, col)
				c.text(line.x+8, line.y+14, fit(starters[i].what, (line.w-16)/cellW, false), dim)
			} else {
				f := v.files[i]
				if a.srcFile != "" && samePath(filepath.Join(v.proj, filepath.FromSlash(f)), a.srcFile) && a.code.changed() {
					f = "* " + f
				}
				c.text(line.x+8, line.y+3, fit(f, (line.w-16)/cellW, true), col)
			}
			if a.over(line) {
				a.hint = "Double-click or Enter opens it"
				if a.in.down {
					twice := a.in.double
					a.focus, v.at = "sdkfiles", i
					if twice {
						a.do(func() { pick(i) })
					}
				}
			}
		}
	})

	opt := a.panel(rect4{list.x + list.w + 7, r.y, side, list.h}, "GCC")
	x, y, w := opt.x+7, opt.y+6, opt.w-14
	bottom := opt.y + opt.h
	half := (w - 4) / 2
	b := func(row, col int) rect4 {
		return rect4{x + col*(half+4), bottom - 22*row, half + col*(w-2*half-4), 18}
	}
	put := func(t string, col uint32) {
		for _, s := range wrap(t, w/cellW) {
			if y < bottom-22*4-8 || v.tc == nil {
				c.text(x, y, s, col)
				y += 9
			}
		}
	}
	free := v.busy == ""
	if v.tc != nil {
		put("GCC "+v.tc.version+" is ready.", l.good)
		y += 3
		if a.choice("gccc", rect4{x, y, w, 12}, "Use it for all C programs", a.prefs.gccC, true) {
			a.prefs.gccC = !a.prefs.gccC
			a.store()
		}
		if a.over(rect4{x, y, w, 12}) {
			a.hint = "Off: only C programs with #include <...> are built with GCC. Quick C needs nothing"
		}
		y += 16
		if v.proj != "" {
			put("Double-click a file to edit it. The Makefile has the name and the options.", l.dim)
		} else {
			put("Double-click a line to start, or open a folder with a program for Ndless.", l.dim)
		}
		label := "Build"
		if !free {
			label = "Stop"
		}
		tw := w * 40 / 100
		if a.button("sdkbuild", rect4{x, bottom - 88, w - tw - 4, 20}, label, "play", v.proj != "" || !free, true) {
			a.do(func() { a.test.next = false; a.buildProject() })
		}
		if a.button("sdktest", rect4{x + w - tw, bottom - 88, tw, 20}, "Test", "calc", v.proj != "" && free, false) {
			a.do(a.testProject)
		}
		if a.over(rect4{x + w - tw, bottom - 88, tw, 20}) {
			a.hint = "Build the project and play it here, without the calculator (F6)"
		}
		if a.button("sdkfolder", b(3, 0), "Folder", "folder", v.proj != "", false) {
			a.do(func() { a.p.openFolder(v.proj) })
		}
		send := v.made
		if !free {
			send = nil
		}
		a.sendButton("sdksend", b(3, 1), send)
	} else {
		if v.looking || !v.looked {
			put("Looking for GCC...", l.dim)
		} else {
			put("GCC is not on this computer. It is free; the Ndless part is already in this app.", l.text)
			y += 4
			put("1  Press Download GCC. Your browser gets the "+sys.gccExt+" from Arm. It is big. Leave it in Downloads.", l.dim)
			y += 3
			put("2  When it is finished, press Unpack.", l.dim)
			if v.busy == "" && v.zip == "" && time.Since(v.peeked) > 3*time.Second { // it may have arrived
				v.peeked = time.Now()
				v.zip = findGCCZip(downloads())
			}
			if v.zip != "" {
				y += 3
				put("Found "+filepath.Base(v.zip), l.good)
			}
		}
		unpack := "Unpack"
		if !free {
			unpack = "Stop"
		}
		get := rect4{x, bottom - 88, w, 20}
		if a.button("gccget", get, "Download GCC", "add", true, v.zip == "") {
			a.do(func() {
				a.p.openFolder(sys.gccURL)
				v.msg = note{text: "Your browser downloads the " + sys.gccExt + ". When it is finished, press Unpack.", kind: 1}
			})
		}
		if a.over(get) {
			a.hint = "From Arm: " + path.Base(sys.gccURL)
		}
		if a.button("gccpage", b(3, 0), "Versions", "", true, false) {
			a.do(func() { a.p.openFolder(gccPage) })
		}
		if a.over(b(3, 0)) {
			a.hint = "Arm's page with all versions, if the download does not work: " + gccPage
		}
		if a.button("gccunpack", b(3, 1), unpack, "update", v.looked, v.zip != "") {
			a.do(a.unpackGCC)
		}
	}
	if a.button("gccfind", b(2, 0), "Find GCC", "", !v.looking && free, false) {
		a.do(a.pointAtGCC)
	}
	if a.over(b(2, 0)) {
		a.hint = "Choose the folder where the Arm GNU Toolchain is installed"
		if v.tc != nil {
			a.hint = "Now in use: " + v.tc.bin
		}
	}
	if a.button("gcclook", b(2, 1), "Look again", "", !v.looking && free, false) {
		a.do(func() { v.tc = nil; v.looked = false; a.lookGCC() })
	}
	if a.button("projopen", b(1, 0), "Open", "folder", free, false) {
		a.do(func() {
			if d := a.p.pickFolder("Choose the folder of the program, the one with its Makefile"); d != "" {
				a.openProject(d)
			}
		})
	}
	if a.over(b(1, 0)) {
		a.hint = "Open the folder of a program made for the Ndless SDK. You can also drag it in here"
	}
	if a.button("projnew", b(1, 1), "Close it", "", v.proj != "" && free, false) {
		a.do(func() { v.proj, v.read, v.made, v.at, v.top, v.msg = "", false, nil, 0, 0, note{}; a.store() })
	}
	if a.over(b(1, 1)) {
		a.hint = "Close the project to see the list of new projects and samples. The files stay"
	}

	m := v.msg
	if m.text == "" {
		m = note{text: "Bigger programs with C, C++ and assembly, like with the Ndless SDK. Press F1 for how it works.", kind: 4}
	}
	if v.busy != "" {
		m = note{text: v.busy}
	}
	c.text(r.x+2, list.y+list.h+5, fit(m.text, r.w/cellW, false), [5]uint32{l.text, l.good, l.bad, l.warn, l.dim}[m.kind])
	in = a.panel(rect4{r.x, r.y + r.h - logH, r.w - 2, logH - 2}, "Compiler")
	a.view("msgs", in, &a.msgs)
	a.copyButton("copymsgs", in, &a.msgs)
}

// unpackGCC puts the toolchain from Downloads into the app's own folder.
func (a *app) unpackGCC() {
	v := &a.sdk
	if v.busy != "" {
		v.stop()
		return
	}
	file := findGCCZip(downloads())
	if file == "" {
		l := a.p.openFiles("Choose the "+sys.gccExt+" of the Arm GNU Toolchain", "Arm GNU Toolchain|*"+sys.gccExt+"||", false)
		if len(l) == 0 {
			v.msg = note{text: "There is no arm-gnu-toolchain-...-arm-none-eabi" + sys.gccExt + " in Downloads yet.", kind: 3}
			return
		}
		file = l[0]
	}
	ctx, cancel := context.WithCancel(context.Background())
	v.busy, v.cancel, v.msg = "Unpacking GCC...", cancel, note{}
	dir := filepath.Join(a.bigDir(), "gcc")
	go func() {
		tc, err := installGCC(ctx, file, dir, func(p int) {
			a.post(func() {
				if v.busy != "" {
					v.busy = fmt.Sprintf("Unpacking GCC: %d%%.", p)
					if sys.id == "windows" {
						v.busy += " This takes a few minutes, because Windows checks every file."
					}
				}
			})
		})
		a.post(func() {
			v.busy, v.cancel, v.looked = "", nil, true
			cancel()
			if err != nil {
				why := err.Error()
				if errors.Is(err, context.Canceled) {
					why = "stopped"
				}
				v.msg = note{text: "Not unpacked: " + why + "." + blocked(err), kind: 2}
				return
			}
			v.tc, v.folder = tc, ""
			a.store()
			v.msg = note{text: "GCC " + tc.version + " is ready. The " + sys.gccExt + " in Downloads is no longer needed.", kind: 1}
		})
	}()
}

func (a *app) pointAtGCC() {
	d := a.p.pickFolder("Choose the folder of the Arm GNU Toolchain")
	if d == "" {
		return
	}
	v := &a.sdk
	v.looking = true
	go func() {
		var tc *toolchain
		if b := gccIn(d, 3); b != "" {
			if t := (&toolchain{bin: b}); t.check() == nil {
				tc = t
			}
		}
		a.post(func() {
			v.looking, v.looked = false, true
			if tc == nil {
				v.msg = note{text: "There is no " + exeName("arm-none-eabi-gcc") + " in " + d + ".", kind: 2}
				return
			}
			v.tc, v.folder, v.msg = tc, d, note{text: "GCC " + tc.version + " is ready.", kind: 1}
			a.store()
		})
	}()
}
