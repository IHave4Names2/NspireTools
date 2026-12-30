package main

// Finds the line of the source where a tested program stopped. The compilers leave their tables here; the finished
// .tns stays as small as it was.

import (
	"bytes"
	"crypto/sha256"
	"debug/dwarf"
	"debug/elf"
	"fmt"
	"path"
	"sort"
	"strings"
	"sync"
)

type simPlace struct {
	at   int // from the start of the program in memory
	line int
	name string // of the function, or the file
}

var simPlaces struct {
	sync.Mutex
	of map[[32]byte][]simPlace
}

func placeKey(b []byte) [32]byte {
	if len(b) > 32 && string(b[:4]) == "Zehn" { // a label at the end does not matter
		b = b[:min(len(b), int(le.Uint32(b[8:])))]
	}
	return sha256.Sum256(b)
}

func keepPlaces(tns []byte, l []simPlace) {
	if len(l) == 0 {
		return
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].at < l[j].at })
	simPlaces.Lock()
	defer simPlaces.Unlock()
	if len(simPlaces.of) > 40 || simPlaces.of == nil {
		simPlaces.of = map[[32]byte][]simPlace{}
	}
	simPlaces.of[placeKey(tns)] = l
}

func placesOf(tns []byte) []simPlace {
	simPlaces.Lock()
	defer simPlaces.Unlock()
	return simPlaces.of[placeKey(tns)]
}

// elfPlaces reads the line table GCC wrote for the user's own files (-g1).
func elfPlaces(file []byte) (out []simPlace) {
	defer func() { recover() }() // a table that Go does not understand only means no line numbers
	f, err := elf.NewFile(bytes.NewReader(file))
	if err != nil {
		return nil
	}
	d, err := f.DWARF()
	if err != nil {
		return nil
	}
	for r := d.Reader(); ; r.SkipChildren() {
		e, err := r.Next()
		if err != nil || e == nil {
			return out
		}
		l, err := d.LineReader(e)
		if err != nil || l == nil {
			continue
		}
		for {
			var x dwarf.LineEntry
			if l.Next(&x) != nil {
				break
			}
			if x.EndSequence || x.File == nil {
				out = append(out, simPlace{at: int(x.Address)})
			} else {
				out = append(out, simPlace{int(x.Address), x.Line, path.Base(strings.ReplaceAll(x.File.Name, "\\", "/"))})
			}
		}
	}
}

func findPlace(l []simPlace, at int) *simPlace {
	i := sort.Search(len(l), func(i int) bool { return l[i].at > at })
	if i == 0 || l[i-1].line <= 0 {
		return nil
	}
	return &l[i-1]
}

// where looks for the user's own line: at the instruction itself, or in a function that called it.
func (m *simMachine) where() *simPlace {
	if len(m.places) == 0 {
		return nil
	}
	if p := findPlace(m.places, int(int32(m.pc-simBase))); p != nil {
		return p
	}
	called := func(v uint32) *simPlace { // is it an address to return to
		o := v&^1 - 4 - simLow
		if o >= simSize-4 || v&3 != 0 {
			return nil
		}
		if op := le.Uint32(m.ram[o:]); op&0x0F000000 != 0x0B000000 && op&0x0FFFFFF0 != 0x012FFF30 {
			return nil
		}
		return findPlace(m.places, int(int32(v-4-simBase)))
	}
	if p := called(m.r[14]); p != nil {
		return p
	}
	for a := m.r[13] &^ 3; a >= simLow && a < simStack && a < m.r[13]+2048; a += 4 {
		if p := called(le.Uint32(m.ram[a-simLow:])); p != nil {
			return p
		}
	}
	return nil
}

func (p *simPlace) String() string {
	if strings.Contains(p.name, ".") {
		return fmt.Sprintf("line %d of %s", p.line, p.name)
	}
	return fmt.Sprintf("line %d, in %s", p.line, p.name)
}
