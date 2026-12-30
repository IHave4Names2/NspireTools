package main

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// TIVar is one variable from a .8xp/.8xl/.8xg/... file.
type TIVar struct {
	Type byte
	Name string // display name for programs, runtime key for the rest
	Data []byte
	Raw  [8]byte // the name as the calculator stores it
	File string
	Flag byte
}

func le16(b []byte) int { return int(b[0]) | int(b[1])<<8 }

func parseTIFile(b []byte, file string) ([]TIVar, error) {
	if len(b) >= 8 && string(b[:8]) == "**TIFL**" {
		return nil, errors.New("this is a Flash application or an OS file, not a program. Apps are machine code and cannot be converted")
	}
	if len(b) >= 8 && (string(b[:8]) == "**TI82**" || string(b[:8]) == "**TI85**" || string(b[:8]) == "**TI86**" || string(b[:8]) == "**TI73**") {
		return nil, fmt.Errorf("this file is for the TI-%s, which uses a different program format. Only TI-83 and TI-84 family files work", string(b[4:6]))
	}
	if len(b) < 57 || (string(b[:8]) != "**TI83F*" && string(b[:8]) != "**TI83**") {
		return nil, errors.New("not a TI-83 or TI-84 file")
	}
	n := le16(b[53:])
	body := b[55:]
	if len(body) > 65535+2 { // the size field of a big group file wraps around
		n = len(body) - 2
	}
	if n > len(body) {
		n = len(body)
	}
	body = body[:n]
	var out []TIVar
	for len(body) >= 15 {
		hl := le16(body)
		dl := le16(body[2:])
		if hl < 11 || 2+hl+2+dl > len(body) {
			if len(out) == 0 {
				return nil, errors.New("the file is damaged or cut short")
			}
			break
		}
		v := TIVar{Type: body[4] & 0x3F, File: file, Data: body[2+hl+2 : 2+hl+2+dl]}
		if hl >= 13 {
			v.Flag = body[14]
		}
		v.Name = varName(v.Type, body[5:13])
		copy(v.Raw[:], body[5:13])
		out = append(out, v)
		body = body[2+hl+2+dl:]
	}
	if len(out) == 0 {
		return nil, errors.New("the file has no variables in it")
	}
	return out, nil
}

func nameText(b []byte) string {
	var s strings.Builder
	for _, c := range b {
		if c == 0 {
			break
		}
		switch {
		case c == 0x5B:
			s.WriteString("θ")
		case c < 0x80:
			s.WriteByte(c)
		default:
			s.WriteByte('?')
		}
	}
	return s.String()
}

func varName(typ byte, n []byte) string {
	switch typ {
	case 1, 0x0D:
		if n[0] == 0x5D {
			if n[1] < 6 {
				return fmt.Sprintf("L%d", n[1]+1)
			}
			return "@" + nameText(n[1:])
		}
	case 2:
		return "M" + strconv.Itoa(int(n[1]))
	case 4, 7:
		return strconv.Itoa((int(n[1]) + 1) % 10)
	case 3:
		if n[1] >= 0x10 && n[1] <= 0x19 {
			return strconv.Itoa((int(n[1]) - 0x10 + 1) % 10)
		}
		return ""
	}
	return nameText(n)
}

func tiReal(b []byte) (float64, bool) {
	if len(b) < 9 {
		return 0, false
	}
	t := b[0] & 0x1F
	if t != 0 && t != 0x0E {
		return 0, false
	}
	s := fmt.Sprintf("%x", b[2:9])
	f, err := strconv.ParseFloat(s[:1]+"."+s[1:]+"e"+strconv.Itoa(int(b[1])-0x80), 64)
	if err != nil {
		return 0, false
	}
	if b[0]&0x80 != 0 {
		f = -f
	}
	return f, true
}

func luaNum(f float64) string {
	if f == math.Trunc(f) && math.Abs(f) < 1e15 {
		return strconv.FormatFloat(f, 'f', -1, 64)
	}
	return strconv.FormatFloat(f, 'g', -1, 64)
}

func isAsm(d []byte) bool {
	if len(d) < 2 {
		return false
	}
	switch le16([]byte{d[1], d[0]}) {
	case 0xBB6D, 0xBB6C, 0xEF69, 0xEF68, 0xEF7B, 0xEF7A:
		return true
	}
	// TI-83 (non-plus) shells and squished programs
	return d[0] == 0xE7 || d[0] == 0xC9 || (d[0] == 0xD9 && d[1] != 0x3F && d[1] != 0x3E)
}
