package main

// Native programs for calculators with Ndless, in the Zehn format
// (documented in the Ndless SDK, https://github.com/ndless-nspire/Ndless).
// This file is under the Mozilla Public License 1.1 (LICENSES/MPL-1.1.html).

import (
	"bytes"
	"compress/zlib"
	_ "embed"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"strings"
)

//go:embed runner/player.bin
var playerBin []byte

const nativeMark = "made by TI2TNS"

// buildZehn puts a game behind the calculator-side player.
func buildZehn(player []byte, title string, game []byte, more ...int) []byte { // more: addresses inside game
	return buildZehnBy(player, title, "TI2TNS", game, more...)
}

func buildZehnBy(player []byte, title, author string, game []byte, more ...int) []byte {
	le := binary.LittleEndian
	end, nrel, size := int(le.Uint32(player)), int(le.Uint32(player[4:])), int(le.Uint32(player[8:]))
	rel := player[12 : 12+4*nrel]
	code := player[12+4*nrel : 12+4*nrel+size]
	for _, a := range more {
		rel = le.AppendUint32(rel[:len(rel):len(rel)], uint32(end+a))
		nrel++
	}
	image := make([]byte, end+len(game))
	copy(image, code)
	copy(image[end:], game)

	var z bytes.Buffer
	w, _ := zlib.NewWriterLevel(&z, zlib.BestCompression)
	w.Write(image)
	w.Close()

	name := asciiOnly(title)
	extra := []byte(name + "\x00" + author + "\x00" + nativeMark + "\x00")
	for len(extra)%4 != 0 {
		extra = append(extra, 0)
	}
	flags := []uint32{
		8, // name at offset 0
		9 | uint32(len(name)+1)<<8,
		11 | uint32(len(name)+1+len(author)+1)<<8,
		10 | 1<<8,
		4 | 1<<8, 5 | 1<<8, 6 | 1<<8, 7 | 1<<8, // color, clickpad, touchpad, 32 MB
		12 | 1<<8, 13 | 1<<8, // rotated screens, new screen API
	}
	start := 32 + 4*(1+nrel) + 4*len(flags) + len(extra)
	var b []byte
	for _, v := range []int{0x6e68655a, 1, start + z.Len(), 1 + nrel, len(flags), len(extra), start + len(image), 0} {
		b = le.AppendUint32(b, uint32(v))
	}
	b = le.AppendUint32(b, 3) // compressed with zlib
	for i := 0; i < nrel; i++ {
		b = le.AppendUint32(b, le.Uint32(rel[4*i:])<<8) // type 0: add the load address
	}
	for _, f := range flags {
		b = le.AppendUint32(b, f)
	}
	b = append(b, extra...)
	return append(b, z.Bytes()...)
}

// unzehn gives the unpacked program of a file made by buildZehn, or nothing.
func unzehn(b []byte) []byte {
	for i := 0; i+2 < min(len(b), 8192); i++ {
		if b[i] == 0x78 && b[i+1] == 0xDA {
			if r, err := zlib.NewReader(bytes.NewReader(b[i:])); err == nil {
				if out, _ := io.ReadAll(io.LimitReader(r, 8<<20)); len(out) > 64 {
					return out
				}
			}
		}
	}
	return nil
}

func nativeByUs(b []byte) bool {
	return len(b) > 8 && string(b[:4]) == "Zehn" && bytes.Contains(b, []byte(nativeMark))
}

// asmCode returns the machine code of a program, or an explanation of why it cannot run.
func asmCode(body []byte) ([]byte, string) {
	if len(body) < 3 {
		return nil, "the program is empty"
	}
	switch id := int(body[0])<<8 | int(body[1]); id {
	case 0xBB6D:
		return body[2:], ""
	case 0xEF7B:
		return body[2:], ""
	case 0xBB6C, 0xEF7A: // AsmPrgm followed by hexadecimal text
		var h strings.Builder
		for _, t := range tokenize(body[2:]) {
			if t >= 0x30 && t <= 0x39 {
				h.WriteByte(byte(t))
			} else if t >= 0x41 && t <= 0x46 {
				h.WriteByte(byte(t))
			} else if t == tEnd {
				break
			} else if t != tNL && t != tColon && t != tSpace {
				return nil, "its AsmPrgm text has something other than hexadecimal digits in it"
			}
		}
		b, err := hex.DecodeString(h.String())
		if err != nil || len(b) == 0 {
			return nil, "its AsmPrgm text is not complete"
		}
		return b, ""
	case 0xEF69, 0xEF68:
		return nil, "it is machine code for the TI-84 Plus C, an older color calculator that this app does not imitate. Look for the TI-84 Plus CE version or the black-and-white one"
	}
	return nil, "it is machine code for the original TI-83 (without Plus), which has a different operating system. Look for the TI-83 Plus version"
}

// asmStart finds where shells such as Ion and MirageOS would start a program, and its description.
func asmStart(c []byte) (start int, shell byte, desc string) {
	str := func(i int) (string, int) {
		if i < len(c) {
			if n := bytes.IndexByte(c[i:], 0); n >= 0 {
				return string(c[i : i+n]), i + n + 1
			}
		}
		return "", 0
	}
	if len(c) > 4 && (c[0] == 0xC9 || c[0] == 0xAF) {
		if c[0] == 0xC9 && c[1] >= 1 && c[1] <= 3 { // MirageOS: number, 15x15 button, description
			i := 2
			if c[1] == 1 {
				i += 30
			}
			if s, n := str(i); n > 0 && n < len(c) {
				return n, 2, s
			}
		}
		if c[1] == 0x30 || c[1] == 0x18 { // Ion: jump over the description
			s, _ := str(3)
			return 1, 1, s
		}
	}
	return 0, 0, ""
}

// gameData packs a program and its extra variables the way runner/ti.c reads them.
func gameData(name string, code []byte, extra []TIVar) []byte {
	le := binary.LittleEndian
	start, shell, _ := asmStart(code)
	b := []byte("TI84")
	b = le.AppendUint16(b, uint16(start))
	b = append(b, shell, 0)
	t := make([]byte, 24)
	copy(t[:23], asciiOnly(name))
	b = append(b, t...)
	b = le.AppendUint16(b, uint16(1+len(extra)))
	add := func(typ byte, name string, d []byte) {
		n := make([]byte, 8)
		copy(n, strings.ReplaceAll(name, "θ", "\x5B"))
		b = append(append(b, typ), n...)
		b = le.AppendUint16(b, uint16(len(d)))
		b = append(b, d...)
	}
	add(6, name, code)
	for _, v := range extra {
		add(v.Type, v.Name, progBody(v))
	}
	return b
}

const asmRoom = 0xFE66 - 0x9D95 - 200 // user memory of a TI-83 Plus

func asmTooBig(code []byte, extra []TIVar) string {
	n := len(code)
	for _, v := range extra {
		n += len(v.Data) + 15
	}
	if n > asmRoom {
		return fmt.Sprintf("the game and the files added with it need %d bytes, more than the %d a TI-83 Plus has. Convert it with fewer extra files", n, asmRoom)
	}
	return ""
}
