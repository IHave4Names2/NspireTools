package main

// Backups of the calculator: every document in one .zip on the computer, and the way back.

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	backupInfo = "About this backup.txt"
	backupMark = "Backup of a TI-Nspire made by NspireTools"
	backupRoot = "Calculator/" // in the .zip; below it everything is as on the calculator
)

type calcEntry struct {
	path string // on the calculator, from /
	calcFile
}

// everything lists all files and folders of the calculator.
func (k *calcLink) everything(stop func() bool) (out []calcEntry, err error) {
	var walk func(dir string, depth int) error
	walk = func(dir string, depth int) error {
		if stop() {
			return nil
		}
		items, err := k.list(dir)
		if err != nil {
			return err
		}
		for _, it := range items {
			p := joinCalc(dir, it.name)
			out = append(out, calcEntry{p, it})
			if it.dir {
				if depth > 30 {
					return fmt.Errorf("the folders in %s go too deep", p)
				}
				if err = walk(p, depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	err = walk("/", 0)
	return
}

func (a *app) backUp() {
	v := &a.calc
	if !v.on || v.busy != "" {
		return
	}
	to := a.p.saveFile("Save the backup of the calculator", "TI-Nspire backup "+time.Now().Format("2006-01-02")+".zip", "Backups|*.zip||", "zip")
	if to == "" {
		return
	}
	a.with("Backing up", func(k *calcLink) ([]note, error) { return a.writeBackup(k, to) })
}

func (a *app) writeBackup(k *calcLink, to string) (n []note, err error) {
	v, in := &a.calc, a.calc.in
	none := func(why string) []note {
		return []note{{text: "No backup was made: " + why, kind: 2}}
	}
	list, err := k.everything(v.stop.Load)
	if err != nil {
		return none("the calculator's files could not be listed."), err
	}
	total, files := int64(0), 0
	for _, e := range list {
		if !e.dir {
			total += e.size
			files++
		}
	}
	if files == 0 && !v.stop.Load() {
		return none("there are no files on the calculator."), nil
	}

	part := to + ".part" // an older backup stays until the new one is complete
	f, e := os.Create(part)
	if e != nil {
		return none("the file cannot be written there." + blocked(e)), nil
	}
	defer func() {
		f.Close()
		os.Remove(part)
	}()
	z := zip.NewWriter(f)
	saved, before := 0, int64(0)
	var lost []note
	for _, e := range list {
		if v.stop.Load() {
			break
		}
		h := &zip.FileHeader{Name: backupRoot + strings.TrimPrefix(e.path, "/"), Method: zip.Deflate}
		if e.date > 0 {
			h.Modified = time.Unix(e.date, 0).UTC()
		}
		if e.dir {
			h.Name += "/"
			h.Method = zip.Store
			if _, err := z.CreateHeader(h); err != nil {
				return none("the file cannot be written. Is the disk full?"), nil
			}
			continue
		}
		var b []byte
		var why error
		for try := 0; try < 2; try++ {
			b, why = k.receive(e.path, func(at int) { a.step(before+int64(at), total) })
			if isBroken(why) {
				return none("the connection was lost. Connect again and start over."), why
			}
			if why == nil && int64(len(b)) != e.size {
				why = fmt.Errorf("%s did not arrive completely", e.path)
			}
			if why == nil {
				break
			}
		}
		before += e.size
		if why != nil {
			lost = append(lost, note{text: "X  Not in the backup: " + why.Error() + ".", kind: 2})
			continue
		}
		w, err := z.CreateHeader(h)
		if err == nil {
			_, err = w.Write(b)
		}
		if err != nil {
			return none("the file cannot be written. Is the disk full?"), nil
		}
		saved++
	}
	if v.stop.Load() {
		return []note{{text: "Stopped. No backup was made.", kind: 3}}, nil
	}
	if saved == 0 {
		return append(none("no file could be read."), lost...), nil
	}
	w, e := z.Create(backupInfo)
	if e == nil {
		_, e = fmt.Fprintf(w, "%s\r\n\r\nDate: %s\r\nCalculator: %s, %s, OS %s\r\nFiles: %d\r\n\r\nEverything from the calculator's My Documents is in the folder Calculator.\r\nTo put it back, use Restore on the Calculator page of NspireTools.\r\n",
			backupMark, time.Now().Format("2006-01-02 15:04"), in.name, in.model(), in.os, saved)
		for _, x := range lost {
			fmt.Fprintf(w, "\r\n%s", x.text)
		}
	}
	if e == nil {
		e = z.Close()
	}
	if e == nil {
		e = f.Sync()
	}
	if e == nil {
		e = f.Close()
	}
	if e == nil {
		var got int
		if got, e = checkBackup(part); e == nil && got != saved {
			e = fmt.Errorf("%d of %d files", got, saved)
		}
	}
	if e == nil {
		e = os.Rename(part, to)
	}
	if e != nil {
		return none("the file on the computer is not complete." + blocked(e)), nil
	}
	n = []note{{text: fmt.Sprintf("Backed up %s, %s.", plural(saved, "file"), size(uint64(total))), kind: 1}, {text: to}}
	if len(lost) > 0 {
		n[0] = note{text: fmt.Sprintf("Backed up %s, but %d could not be read.", plural(saved, "file"), len(lost)), kind: 3}
		n = append(n, lost...)
	}
	a.post(func() { a.finished(len(lost) == 0, filepath.Dir(to)) })
	return n, nil
}

// checkBackup reads all of a backup again, which also compares the checksums.
func checkBackup(file string) (files int, err error) {
	z, _, err := openBackup(file)
	if err != nil {
		return 0, err
	}
	defer z.Close()
	for _, f := range z.File {
		if !strings.HasPrefix(f.Name, backupRoot) || strings.HasSuffix(f.Name, "/") {
			continue
		}
		r, err := f.Open()
		if err != nil {
			return 0, err
		}
		_, err = io.Copy(io.Discard, r)
		r.Close()
		if err != nil {
			return 0, err
		}
		files++
	}
	return
}

func openBackup(file string) (*zip.ReadCloser, string, error) {
	z, err := zip.OpenReader(file)
	if err != nil {
		return nil, "", fmt.Errorf("%s is damaged or is no .zip", filepath.Base(file))
	}
	if f, err := z.Open(backupInfo); err == nil {
		b, _ := io.ReadAll(io.LimitReader(f, 4096))
		f.Close()
		if strings.HasPrefix(string(b), backupMark) {
			return z, string(b), nil
		}
	}
	z.Close()
	return nil, "", fmt.Errorf("%s is not a backup made by NspireTools", filepath.Base(file))
}

func (a *app) restore() {
	v := &a.calc
	if !v.on || v.busy != "" {
		return
	}
	pick := a.p.openFiles("Choose a backup", "Backups|*.zip||", false)
	if len(pick) == 0 {
		return
	}
	z, about, err := openBackup(pick[0])
	if err != nil {
		v.log.set(note{text: err.Error() + ".", kind: 2})
		return
	}
	z.Close()
	var facts []string
	for _, l := range strings.Split(strings.ReplaceAll(about, "\r", ""), "\n") {
		if strings.HasPrefix(l, "Date: ") || strings.HasPrefix(l, "Calculator: ") || strings.HasPrefix(l, "Files: ") {
			facts = append(facts, l)
		}
	}
	a.ask("Restore this backup?", strings.Join(facts, "\n")+"\n\nOnly missing: puts back what is no longer on the calculator.\nReplace all: also puts the old version over every file that is still there. Newer game saves are lost.\n\nFiles that are not in the backup stay either way.", []string{"Only missing", "Replace all", "Cancel"}, func(n int) {
		if n == 0 || n == 1 {
			a.with("Restoring", func(k *calcLink) ([]note, error) { return a.readBackup(k, pick[0], n == 1) })
		}
	})
}

func (a *app) readBackup(k *calcLink, file string, replace bool) (n []note, err error) {
	v := &a.calc
	fail := func(t string) []note { return []note{{text: "Nothing was restored: " + t, kind: 2}} }
	if _, e := checkBackup(file); e != nil { // before anything on the calculator changes
		return fail("the backup is damaged."), nil
	}
	z, _, e := openBackup(file)
	if e != nil {
		return fail(e.Error() + "."), nil
	}
	defer z.Close()
	now, err := k.everything(v.stop.Load)
	if err != nil {
		return fail("the calculator's files could not be listed."), err
	}
	there := map[string]calcEntry{}
	for _, e := range now {
		there[strings.ToLower(e.path)] = e
	}
	var todo []*zip.File
	var dirs []string
	need, total, kept := int64(0), int64(0), 0
	made := map[string]bool{}
	folder := func(p string) { // with those above it
		for i, c := range p[1:] + "/" {
			if d := p[:i+1]; c == '/' && !made[strings.ToLower(d)] {
				made[strings.ToLower(d)] = true
				if _, ok := there[strings.ToLower(d)]; !ok {
					dirs = append(dirs, d)
				}
			}
		}
	}
	for _, f := range z.File {
		rel, ok := strings.CutPrefix(f.Name, backupRoot)
		if !ok || rel == "" {
			continue
		}
		p := "/" + strings.TrimSuffix(rel, "/")
		if strings.Contains(p+"/", "/../") || strings.Contains(p+"/", "/./") || strings.Contains(p, "//") {
			continue
		}
		if strings.HasSuffix(rel, "/") {
			folder(p)
			continue
		}
		old, on := there[strings.ToLower(p)]
		if on && (!replace || old.dir) {
			kept++
			continue
		}
		if up := upCalc(p); up != "/" {
			folder(up)
		}
		todo = append(todo, f)
		total += int64(f.UncompressedSize64)
		need += int64(f.UncompressedSize64) - old.size
	}
	if v.in.total > 0 && need > int64(v.in.free) {
		return fail(fmt.Sprintf("this needs %s and the calculator has %s free.", size(uint64(need)), size(v.in.free))), nil
	}
	for _, d := range dirs {
		if v.stop.Load() {
			break
		}
		if e := k.mkdir(d); isBroken(e) {
			return fail("the connection was lost."), e
		} else if e != nil {
			n = append(n, note{text: "X  " + e.Error() + ".", kind: 2})
		}
	}
	back, before := 0, int64(0)
	head := func(kind byte, t string) []note {
		return append([]note{{text: t, kind: kind}}, n...)
	}
	for _, f := range todo {
		if v.stop.Load() {
			break
		}
		p := "/" + strings.TrimPrefix(f.Name, backupRoot)
		var b []byte
		r, e := f.Open()
		if e == nil {
			b, e = io.ReadAll(r)
			r.Close()
		}
		if e == nil {
			e = k.send(p, b, func(at int) { a.step(before+int64(at), total) })
		}
		before += int64(f.UncompressedSize64)
		if isBroken(e) {
			return head(2, fmt.Sprintf("Only %d of %s came back before the connection was lost, and %s may be incomplete. Connect again and restore again.", back, plural(len(todo), "file"), p)), e
		} else if e != nil {
			n = append(n, note{text: "X  " + e.Error() + ".", kind: 2})
			continue
		}
		back++
	}
	if kept > 0 {
		n = append(n, note{text: plural(kept, "file") + " still on the calculator stayed as they are."})
		if kept == 1 {
			n[len(n)-1].text = "1 file still on the calculator stayed as it is."
		}
	}
	switch {
	case v.stop.Load():
		return head(3, fmt.Sprintf("Stopped after %d of %s.", back, plural(len(todo), "file"))), nil
	case len(todo) == 0:
		return head(1, "Nothing to restore: every file of the backup is still there."), nil
	case back < len(todo):
		return head(3, fmt.Sprintf("Restored %d of %s.", back, plural(len(todo), "file"))), nil
	}
	a.post(func() { a.finished(true, "") })
	return head(1, "Restored "+plural(back, "file")+"."), nil
}
