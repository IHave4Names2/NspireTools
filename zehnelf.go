package main

// From the linker's .elf file to a program Ndless can start: the work of genzehn in the Ndless SDK.
// This file is under the Mozilla Public License 1.1 (LICENSES/MPL-1.1.html).

import (
	"bytes"
	"compress/zlib"
	"debug/elf"
	"encoding/binary"
	"errors"
	"fmt"
	"sort"
)

// zehnInfo is what genzehn takes on its command line. Zero means not given; the pointers tell yes, no and not given apart.
type zehnInfo struct {
	name, author, notice            string
	version                         uint32
	min, max, revMin, revMax        uint32
	noColor, noClick, noTouch, no32 bool
	hww, blit                       *bool
}

func elfToZehn(file []byte, z zehnInfo) ([]byte, error) {
	f, err := elf.NewFile(bytes.NewReader(file))
	if err != nil {
		return nil, errors.New("the linker's file cannot be read")
	}
	le := binary.LittleEndian
	if f.Machine != elf.EM_ARM || f.Class != elf.ELFCLASS32 || f.ByteOrder != binary.ByteOrder(le) {
		return nil, errors.New("this program is not for the calculator's processor")
	}
	syms, _ := f.Symbols()
	oldAPI, newAPI := false, false
	missing := map[uint32]bool{}
	atZero := map[uint32]bool{}
	for i, s := range syms {
		n := uint32(i + 1)
		switch s.Name {
		case "_genzehn_new_lcd_api", "lcd_blit":
			newAPI = newAPI || s.Section != elf.SHN_UNDEF
		case "_genzehn_old_lcd_api", "genzehn_old_lcd_api":
			oldAPI = true
		}
		if s.Section == elf.SHN_UNDEF {
			if elf.ST_BIND(s.Info) != elf.STB_WEAK && elf.ST_TYPE(s.Info) != elf.STT_NOTYPE {
				return nil, fmt.Errorf("nothing defines %s", s.Name)
			}
			missing[n] = true
		} else if s.Value == 0 {
			atZero[n] = true
		}
	}

	// the memory image
	var image []byte
	bss := 0
	var got *elf.Section
	for _, s := range f.Sections {
		if s.Flags&elf.SHF_ALLOC == 0 || s.Size == 0 {
			continue
		}
		at := int(s.Addr)
		if at+int(s.Size) >= 1<<24 {
			return nil, errors.New("the program is bigger than 16 MB, the most Ndless can load. Get big arrays with malloc instead")
		}
		if at < len(image)+bss {
			return nil, fmt.Errorf("the parts %s and the one before overlap", s.Name)
		}
		if s.Type == elf.SHT_NOBITS {
			bss = at + int(s.Size) - len(image)
			continue
		}
		b, err := s.Data()
		if err != nil {
			return nil, errors.New("the linker's file is damaged")
		}
		image = append(append(image, make([]byte, at-len(image))...), b...)
		bss = 0
		if s.Name == ".got" {
			got = s
		}
	}
	if len(image) == 0 {
		return nil, errors.New("the program is empty")
	}
	total := len(image) + bss
	for len(image)%4 != 0 {
		image = append(image, 0)
	}
	total = max(total, len(image))
	word := func(a uint32) uint32 {
		if int(a)+4 > len(image) {
			return 0
		}
		return le.Uint32(image[a:])
	}

	// addresses that change with the place in memory
	var rel []uint32
	odd := false
	add := func(kind, at uint32) { rel = append(rel, at<<8|kind) }
	undo := map[uint32]bool{}
	gotZero, gotWeak := false, false
	if got != nil {
		end := uint32(got.Addr + got.Size)
		if got.Addr%4 != 0 || word(end-4) != 0xFFFFFFFF {
			return nil, errors.New("the table of addresses has no end")
		}
		add(1, uint32(got.Addr))
	}
	for _, s := range f.Sections {
		if s.Type != elf.SHT_REL && s.Type != elf.SHT_RELA || int(s.Info) >= len(f.Sections) || f.Sections[s.Info].Flags&elf.SHF_ALLOC == 0 {
			continue // the tables for the tester do not go into the program
		}
		if s.Type == elf.SHT_RELA {
			return nil, errors.New("this kind of relocation is not known (RELA)")
		}
		b, err := s.Data()
		if err != nil {
			return nil, errors.New("the linker's file is damaged")
		}
		for ; len(b) >= 8; b = b[8:] {
			at, info := le.Uint32(b), le.Uint32(b[4:])
			sym, kind := info>>8, elf.R_ARM(info&255)
			switch kind {
			case elf.R_ARM_GOT32:
				if missing[sym] && got != nil {
					undo[uint32(got.Addr)+word(at)] = true
				}
				gotZero = gotZero || atZero[sym]
			case elf.R_ARM_GOT_PREL:
				gotWeak = gotWeak || missing[sym]
				gotZero = gotZero || atZero[sym]
			case elf.R_ARM_ABS32, elf.R_ARM_TARGET1:
				if missing[sym] {
					continue
				}
				if int(at)+4 > len(image) {
					return nil, errors.New("an address lies outside of the program")
				}
				if at%4 != 0 && !odd {
					odd = true
					add(4, 0)
				}
				add(0, at)
			case elf.R_ARM_MOVW_ABS_NC, elf.R_ARM_MOVT_ABS, elf.R_ARM_THM_MOVW_ABS_NC, elf.R_ARM_THM_MOVT_ABS:
				return nil, errors.New("a part of the program was compiled for a newer processor. Leave out other -mcpu and -march options")
			}
		}
	}
	if gotWeak && !gotZero { // which slots belong to them is not in the file, but they are the ones with 0
		for a := uint32(got.Addr) + 12; a < uint32(got.Addr+got.Size)-4; a += 4 {
			if word(a) == 0 {
				undo[a] = true
			}
		}
	}
	var u []uint32
	for a := range undo {
		u = append(u, a)
	}
	sort.Slice(u, func(i, j int) bool { return u[i] < u[j] })
	for _, a := range u {
		add(2, a)
	}

	// flags and texts
	var extra []byte
	var flags []uint32
	flag := func(kind, v uint32) { flags = append(flags, v<<8|kind) }
	str := func(kind uint32, s string) {
		if s = asciiOnly(s); s != "" {
			flag(kind, uint32(len(extra)))
			extra = append(append(extra, s...), 0)
		}
	}
	str(8, z.name)
	by := z.author
	if by == "" {
		by = "TI2TNS"
	}
	str(9, by)
	flag(10, max(1, z.version))
	notice := nativeMark
	if z.notice != "" {
		notice = z.notice + " - " + nativeMark
	}
	str(11, notice)
	for i, v := range []uint32{z.min, z.max, z.revMin, z.revMax} {
		if v > 0 {
			flag(uint32(i), v)
		}
	}
	blit := newAPI && !oldAPI
	if z.blit != nil {
		blit = *z.blit
	}
	hww := blit
	if z.hww != nil {
		hww = *z.hww
	}
	flag(4, 1-b2u(z.noColor))
	flag(5, 1-b2u(z.noClick))
	flag(6, 1-b2u(z.noTouch))
	flag(7, 1-b2u(z.no32))
	flag(12, b2u(hww))
	flag(13, b2u(blit))
	for len(extra)%4 != 0 {
		extra = append(extra, 0)
	}

	var packed bytes.Buffer
	w, _ := zlib.NewWriterLevel(&packed, zlib.BestCompression)
	w.Write(image)
	w.Close()
	start := 32 + 4*(1+len(rel)) + 4*len(flags) + len(extra)
	var b []byte
	for _, v := range []int{0x6e68655a, 1, start + packed.Len(), 1 + len(rel), len(flags), len(extra), start + total, int(f.Entry)} {
		b = le.AppendUint32(b, uint32(v))
	}
	b = le.AppendUint32(b, 3) // compressed with zlib
	for _, v := range rel {
		b = le.AppendUint32(b, v)
	}
	for _, v := range flags {
		b = le.AppendUint32(b, v)
	}
	b = append(b, extra...)
	return append(b, packed.Bytes()...), nil
}
