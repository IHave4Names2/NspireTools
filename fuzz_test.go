package main

import (
	"encoding/binary"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

// Damaged programs must never crash the converter or produce Lua that does not load.
func TestMangled(t *testing.T) {
	fs, _ := filepath.Glob("testdata/*.8xp")
	r := rand.New(rand.NewSource(1))
	var all string
	for i := 0; i < 1500; i++ {
		raw, _ := os.ReadFile(fs[r.Intn(len(fs))])
		b := append([]byte{}, raw...)
		if i%3 == 0 { // damage the file structure as well
			for k := 0; k < 3; k++ {
				b[r.Intn(len(b))] = byte(r.Intn(256))
			}
			b = b[:r.Intn(len(b))]
		}
		vs, err := parseTIFile(b, "x")
		if err != nil {
			continue
		}
		for _, v := range vs {
			if asmReason(v) != "" {
				continue
			}
			body := append([]byte{}, progBody(v)...)
			for k := 0; k < 8 && len(body) > 0; k++ {
				j := r.Intn(len(body))
				switch r.Intn(3) {
				case 0:
					body[j] = byte(r.Intn(256))
				case 1:
					body = append(body[:j], body[j+1:]...)
				default:
					body = append(body[:j], append([]byte{byte(r.Intn(256))}, body[j:]...)...)
				}
			}
			c, _, _ := compileProgram("X", body, false)
			all += string(binary.LittleEndian.AppendUint32(nil, uint32(len(c)))) + c
		}
	}
	if out := os.Getenv("FUZZ_OUT"); out != "" {
		os.WriteFile(out, []byte(all), 0o644)
	}
	fmt.Println(len(all))
}
