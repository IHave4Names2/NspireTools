package main

// Talking to a TI-Nspire CX II over its USB cable. usb_windows.go moves the bytes.
//
// Two layers: the CX II wraps everything in small numbered messages ("NNSE", 12-byte header), and inside those travel
// the packets every TI-Nspire uses ("NavNet", 16-byte header). How they look was worked out by the people behind
// libnspire (tangrs, Vogtinator), n-link (lights0123), nspirelink (CalcPlex) and Hackspire. This code is written new.

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
	"time"
)

// pipe is an open USB connection. A read returns what one USB transfer brought.
type pipe interface {
	read(buf []byte, wait time.Duration) (int, error)
	write(b []byte) error
	close()
}

// usbBus finds calculators.
type usbBus interface {
	find() usbFound
	open() (pipe, error)
}

type usbFound struct {
	here  bool   // a CX II is plugged in
	old   bool   // another TI-Nspire is
	about string // what the system knows about it, for reports
	sick  bool   // something is plugged in that the system could not get an answer from
	all   string // everything of TI that was seen, and how much there is, for reports
}

var errTaken = errors.New("another program is using the calculator. Close TI's software, and browser tabs that are connected to it")
var errWait = errors.New("the calculator did not answer")

// linkError ends the connection, unlike a refusal by the calculator.
type linkError struct{ error }

func broken(s string, x ...any) error { return linkError{fmt.Errorf(s, x...)} }
func isBroken(err error) bool         { var l linkError; return errors.As(err, &l) }

const (
	maxNav   = 1440 // bytes in one packet
	maxPath  = 239
	svcInfo  = 0x4020
	svcShot  = 0x4024
	svcFiles = 0x4060
	svcBye   = 0x40DE

	msgAddr, msgTime, msgStream, msgAsk, msgAck = 1, 2, 4, 8, 0x80
	addrMe, addrAll, addrCalc                   = 0xFE, 0xFF, 1
)

type calcLink struct {
	p         pipe
	buf       []byte
	seq       uint16
	last      int // number of the newest stream message
	greeted   bool
	skipped   bool // no greeting came, so it may still come
	held      [][]byte
	mine, its uint16 // services of the running talk
	slow      time.Duration
	write     time.Duration
}

/* ---- the messages of the CX II ---- */

func nnseSum(b []byte) uint16 {
	n := uint32(0)
	for i, v := range b {
		if i&1 == 0 {
			n += uint32(v) << 8
		} else {
			n += uint32(v)
		}
	}
	for n > 0xFFFF {
		n = n>>16 + n&0xFFFF
	}
	return uint16(n)
}

type nnse struct {
	misc, service, from, to, extra, flags byte
	seq                                   uint16
	data                                  []byte
}

func (m nnse) bytes() []byte {
	b := []byte{m.misc, m.service, m.from, m.to, m.extra, m.flags}
	b = binary.BigEndian.AppendUint16(b, uint16(12+len(m.data)))
	b = binary.BigEndian.AppendUint16(b, m.seq)
	b = append(b, 0, 0)
	b = append(b, m.data...)
	binary.BigEndian.PutUint16(b[10:], ^nnseSum(b))
	return b
}

func (k *calcLink) put(m nnse) error {
	if err := k.p.write(m.bytes()); err != nil {
		return broken("%v", err)
	}
	return nil
}

// tell sends a message that wants no receipt.
func (k *calcLink) tell(service byte, data ...byte) error {
	k.seq++
	return k.put(nnse{service: service, from: addrMe, to: addrCalc, seq: k.seq - 1, data: data})
}

// next reads one message. It is nil when what came was damaged; the calculator sends that again.
func (k *calcLink) next(wait time.Duration) (*nnse, error) {
	var got []byte
	need := 12
	for len(got) < need {
		n, err := k.p.read(k.buf, wait)
		if err == errWait {
			return nil, err
		} else if err != nil {
			return nil, broken("%v", err)
		}
		got = append(got, k.buf[:n]...)
		if len(got) >= 12 {
			need = int(binary.BigEndian.Uint16(got[6:]))
			if need < 12 || need > 12+1472 {
				return nil, nil
			}
		}
	}
	got = got[:need] // the calculator pads some messages with one more byte
	if nnseSum(got) != 0xFFFF {
		return nil, nil
	}
	return &nnse{got[0], got[1], got[2], got[3], got[4], got[5], binary.BigEndian.Uint16(got[8:]), got[12:]}, nil
}

// react answers what the calculator asks on its own and returns the packet if the message carried one.
func (k *calcLink) react(m *nnse) (packet []byte, err error) {
	if m == nil || m.to != addrMe && m.to != addrAll || m.service&msgAck != 0 {
		return nil, nil
	}
	if m.flags&1 != 0 {
		if err = k.put(nnse{m.misc, m.service | msgAck, m.to, m.from, m.extra, m.flags &^ 1, m.seq, nil}); err != nil {
			return
		}
	}
	switch m.service {
	case msgAddr:
		if len(m.data) > 0 && m.data[0] == 0 {
			for i := 0; i < 2 && err == nil; i++ { // after plugging in again the first answer can get lost
				err = k.tell(msgAddr, 0x80)
			}
		}
	case msgTime:
		if len(m.data) > 0 && m.data[0] == 0 {
			d := make([]byte, 17)
			d[0] = 0x80
			binary.BigEndian.PutUint32(d[1:], uint32(time.Now().Unix()))
			err = k.tell(msgTime, d...)
			k.greeted = true
		}
	case msgAsk:
		if len(m.data) == 1 && m.data[0] == 1 {
			err = k.tell(msgAsk, 0x81, 3)
		}
	case msgStream:
		if m.flags&8 != 0 && int(m.seq) == k.last { // the same one again, because the receipt was late
			return
		}
		k.last = int(m.seq)
		return m.data, nil
	}
	return
}

const patience = 500 // messages read while waiting for a certain one

func (k *calcLink) greet(wait time.Duration) error {
	for i := 0; i < patience && !k.greeted; i++ {
		m, err := k.next(wait)
		if err != nil {
			return err
		}
		if _, err = k.react(m); err != nil {
			return err
		}
	}
	if !k.greeted {
		return errWait
	}
	return nil
}

func (k *calcLink) sendPacket(p []byte) error {
	seq := k.seq
	k.seq++
	if err := k.put(nnse{service: msgStream, from: addrMe, to: addrCalc, flags: 1, seq: seq, data: p}); err != nil {
		return err
	}
	for i := 0; i < patience; i++ {
		m, err := k.next(k.write)
		if err == errWait {
			return broken("%v", err)
		} else if err != nil {
			return err
		}
		in, err := k.react(m)
		if err != nil {
			return err
		}
		if in != nil {
			k.held = append(k.held, in)
		}
		if m == nil {
			continue
		}
		if k.skipped && m.service == msgAddr { // it wanted to be greeted after all
			k.skipped, k.greeted = false, false
			if err = k.greet(k.write); err != nil {
				return broken("%v", err)
			}
			return k.sendPacket(p)
		}
		if m.to == addrMe && m.service == msgStream|msgAck && m.seq == seq {
			k.skipped = false
			return nil
		}
	}
	return broken("the calculator did not confirm what was sent")
}

func (k *calcLink) readPacket(wait time.Duration) ([]byte, error) {
	if len(k.held) > 0 {
		p := k.held[0]
		k.held = k.held[1:]
		return p, nil
	}
	for i := 0; i < patience; i++ {
		m, err := k.next(wait)
		if err == errWait {
			return nil, broken("%v", err)
		} else if err != nil {
			return nil, err
		}
		if p, err := k.react(m); p != nil || err != nil {
			return p, err
		}
	}
	return nil, broken("the calculator sent nothing useful")
}

/* ---- the packets inside ---- */

func navSum(b []byte) uint16 {
	s := uint16(0)
	for _, v := range b {
		a := uint16(v)<<8 | s>>8
		s &= 0xFF
		t := ((s&15)<<4 ^ s) << 8
		u := t >> 5
		s = u>>7 ^ a ^ t ^ u
	}
	return s
}

func headSum(b []byte) (s byte) {
	for _, v := range b[:15] {
		s += v
	}
	return
}

func navPacket(from, to uint16, ack byte, data []byte) []byte {
	size := byte(255)
	body := data
	if len(data) < 255 {
		size = byte(len(data))
	} else {
		body = append(binary.BigEndian.AppendUint32(nil, uint32(len(data))), data...)
	}
	b := make([]byte, 16, 16+len(body))
	for i, v := range []uint16{0x54FD, 0x6400, from, 0x6401, to, navSum(body)} {
		binary.BigEndian.PutUint16(b[2*i:], v)
	}
	b[12], b[13] = size, ack
	b[15] = headSum(b)
	return append(b, body...)
}

func openPacket(b []byte) (from, to uint16, data []byte, ok bool) {
	if len(b) < 16 || b[0] != 0x54 || b[1] != 0xFD || headSum(b) != b[15] {
		return
	}
	data = b[16:]
	n := int(b[12])
	if n == 255 {
		if len(data) < 4 {
			return
		}
		n = 4 + int(binary.BigEndian.Uint32(data))
	}
	if n < 0 || n > len(data) || navSum(data[:n]) != binary.BigEndian.Uint16(b[10:]) {
		return
	}
	data = data[:n]
	if b[12] == 255 {
		data = data[4:]
	}
	return binary.BigEndian.Uint16(b[4:]), binary.BigEndian.Uint16(b[8:]), data, true
}

func (k *calcLink) say(data ...byte) error { return k.sendPacket(navPacket(k.mine, k.its, 0, data)) }

func (k *calcLink) hear(wait time.Duration) ([]byte, error) {
	for {
		b, err := k.readPacket(wait)
		if err != nil {
			return nil, err
		}
		from, to, data, ok := openPacket(b)
		if !ok {
			return nil, broken("the calculator sent something damaged")
		}
		if to == k.mine {
			return data, nil
		}
		// A talk the calculator starts by itself: say goodbye back, turn down the rest.
		code := uint16(0xD3)
		if to == svcBye {
			code = 0xFE
		}
		if err = k.sendPacket(navPacket(code, from, 10, []byte{byte(to >> 8), byte(to)})); err != nil {
			return nil, err
		}
	}
}

func (k *calcLink) ask(data ...byte) ([]byte, error) {
	if err := k.say(data...); err != nil {
		return nil, err
	}
	return k.hear(k.slow)
}

// talk opens a service, runs f, and closes it again.
func (k *calcLink) talk(service uint16, f func() error) error {
	k.its = service
	err := f()
	if isBroken(err) {
		return err
	}
	if e := k.sendPacket(navPacket(svcBye, service, 0, []byte{byte(k.mine >> 8), byte(k.mine)})); e != nil {
		return e
	}
	if k.mine++; k.mine < 0x8000 {
		k.mine = 0x8000
	}
	return err
}

// connect starts a conversation on a freshly opened cable.
func connect(p pipe) (*calcLink, error) { return connectWith(p, 3*time.Second, 10*time.Second) }

func connectWith(p pipe, first, slow time.Duration) (*calcLink, error) {
	k := &calcLink{p: p, buf: make([]byte, 2048), last: -1, slow: slow, write: slow, mine: 0x4003, its: 0x4003}
	if err := k.greet(first); err == errWait {
		// A calculator that was connected before says nothing and just wants to go on.
		k.greeted, k.skipped = true, true
	} else if err != nil {
		return nil, err
	}
	if err := k.say(0x64, 0x01, 0xFF, 0x00); err != nil {
		return nil, err
	}
	k.mine = 0x8000
	return k, nil
}

/* ---- what the calculator can do ---- */

// refusal turns the calculator's answer into words.
func refusal(r []byte, what string) error {
	if len(r) == 2 && r[0] == 0xFF && r[1] == 0 {
		return nil
	}
	why := "the calculator said no"
	if len(r) >= 2 && r[0] == 0xFF {
		switch r[1] {
		case 0x09:
			why = "the folder does not exist on the calculator"
		case 0x0A:
			why = "it is not on the calculator any more"
		case 0x0C:
			why = "there may be no room left on the calculator"
		case 0x12:
			why = "that name is taken"
		case 0x14:
			why = "the calculator does not accept this name"
		case 0x15:
			why = "the calculator only takes .tns files"
		case 0x18:
			why = "the folder is not empty"
		default:
			why += fmt.Sprintf(" (code %02X)", r[1])
		}
	}
	return errors.New(what + ": " + why)
}

func pathBytes(head []byte, paths ...string) ([]byte, error) {
	for _, p := range paths {
		if len(p) > maxPath {
			return nil, errors.New(p + ": the name is too long for the calculator")
		}
		b := append([]byte(p), 0)
		for len(b) < 9 {
			b = append(b, 0)
		}
		head = append(head, b...)
	}
	return head, nil
}

func cutName(b []byte) (string, []byte, bool) {
	i := bytes.IndexByte(b, 0)
	if i < 0 {
		return "", nil, false
	}
	return string(b[:i]), b[min(len(b), max(i, 8)+1):], true
}

type calcInfo struct {
	name, os         string
	cas              bool
	free, total      uint64
	battery          byte
	charging         bool
	fileExt, osExt   string
	width, height, b int
}

func (k *calcLink) info() (in calcInfo, err error) {
	err = k.talk(svcInfo, func() error {
		r, err := k.ask(1)
		if err != nil {
			return err
		}
		if len(r) < 66 {
			return errors.New("the calculator did not say what it is")
		}
		b := r[1:]
		in.free, in.total = binary.BigEndian.Uint64(b), binary.BigEndian.Uint64(b[8:])
		in.battery, in.charging = b[32], b[34] != 0
		in.os = fmt.Sprintf("%d.%d.%d.%d", b[36], b[37]/10, b[37]%10, binary.BigEndian.Uint16(b[38:]))
		in.width, in.height, in.b = int(binary.BigEndian.Uint16(b[58:])), int(binary.BigEndian.Uint16(b[60:])), int(b[62])
		in.cas = b[64] == 0x0E || b[64] == 0x0F
		if r, err = k.ask(2); err != nil {
			return err
		}
		if len(r) > 1 {
			in.name, _, _ = strings.Cut(string(r[1:]), "\x00")
		}
		if r, err = k.ask(3); err != nil {
			return err
		}
		if len(r) > 1 {
			if s := strings.Split(string(r[1:]), "\x00"); len(s) > 1 {
				in.fileExt, in.osExt = s[0], strings.ToLower(s[1])
				if strings.HasPrefix(in.osExt, ".tcc") || strings.HasPrefix(in.osExt, ".tnc") {
					in.cas = true
				} else if in.osExt != "" {
					in.cas = false
				}
			}
		}
		return nil
	})
	return
}

type calcFile struct {
	name string
	size int64
	date int64
	dir  bool
}

func (k *calcLink) list(path string) (out []calcFile, err error) {
	err = k.talk(svcFiles, func() error {
		q, err := pathBytes([]byte{0x0D}, path)
		if err != nil {
			return err
		}
		r, err := k.ask(append(q, 0)...)
		if err != nil {
			return err
		}
		if len(r) >= 2 && r[0] == 0xFF && r[1] != 0 {
			return refusal(r, path)
		}
		for len(out) < 20000 {
			if r, err = k.ask(0x0E); err != nil {
				return err
			}
			if len(r) == 0 || r[0] == 0xFF {
				break
			}
			if len(r) < 4 {
				return broken("the calculator sent a list that cannot be read")
			}
			name, rest, ok := cutName(r[3:])
			if !ok || len(rest) < 9 {
				return broken("the calculator sent a list that cannot be read")
			}
			if name == "." || name == ".." || name == "" {
				continue
			}
			out = append(out, calcFile{name, int64(binary.BigEndian.Uint32(rest)), int64(binary.BigEndian.Uint32(rest[4:])), rest[8] == 1})
		}
		_, err = k.ask(0x0F)
		return err
	})
	return
}

func (k *calcLink) order(what string, head []byte, end bool, paths ...string) error {
	return k.talk(svcFiles, func() error {
		q, err := pathBytes(head, paths...)
		if err != nil {
			return err
		}
		if end {
			q = append(q, 0)
		}
		r, err := k.ask(q...)
		if err != nil {
			return err
		}
		return refusal(r, what)
	})
}

func (k *calcLink) mkdir(path string) error  { return k.order(path, []byte{0x0A, 3}, false, path) }
func (k *calcLink) rmdir(path string) error  { return k.order(path, []byte{0x0B, 3}, false, path) }
func (k *calcLink) delete(path string) error { return k.order(path, []byte{9, 1}, true, path) }
func (k *calcLink) rename(from, to string) error {
	return k.order(from, []byte{0x21, 1}, true, from, to)
}

func (k *calcLink) send(path string, data []byte, progress func(int)) error {
	return k.talk(svcFiles, func() error {
		q, err := pathBytes([]byte{3, 1}, path)
		if err != nil {
			return err
		}
		r, err := k.ask(binary.BigEndian.AppendUint32(q, uint32(len(data)))...)
		if err != nil {
			return err
		}
		if len(r) == 0 || r[0] != 4 {
			return refusal(r, path)
		}
		for at := 0; at < len(data); {
			n := min(maxNav-1, len(data)-at)
			if err = k.say(append([]byte{5}, data[at:at+n]...)...); err != nil {
				return err
			}
			at += n
			progress(at)
		}
		if r, err = k.hear(6 * k.slow); err != nil { // it answers after writing the file
			return err
		}
		return refusal(r, path)
	})
}

func (k *calcLink) receive(path string, progress func(int)) (out []byte, err error) {
	err = k.talk(svcFiles, func() error {
		q, err := pathBytes([]byte{7, 1}, path)
		if err != nil {
			return err
		}
		r, err := k.ask(q...)
		if err != nil {
			return err
		}
		if len(r) < 15 || r[0] != 3 {
			return refusal(r, path)
		}
		size := int(binary.BigEndian.Uint32(r[11:]))
		if size > 256<<20 {
			return broken("the calculator says %s is impossibly large", path)
		}
		if err = k.say(4); err != nil {
			return err
		}
		for len(out) < size {
			if r, err = k.hear(k.slow); err != nil {
				return err
			}
			if len(r) < 2 || r[0] != 5 {
				return broken("the calculator stopped in the middle of %s", path)
			}
			out = append(out, r[1:min(len(r), 1+size-len(out))]...)
			progress(len(out))
		}
		return k.say(0xFF, 0)
	})
	if err != nil {
		out = nil
	}
	return
}

type screenPic struct {
	w, h int
	pix  []uint32
}

func (k *calcLink) screen(progress func(done, total int)) (pic *screenPic, err error) {
	err = k.talk(svcShot, func() error {
		r, err := k.ask(0)
		if err != nil {
			return err
		}
		if len(r) < 14 || r[0] != 1 {
			return errors.New("the calculator did not send a picture of its screen")
		}
		size := int(binary.BigEndian.Uint32(r[1:]))
		w, h, bpp := int(binary.BigEndian.Uint16(r[9:])), int(binary.BigEndian.Uint16(r[11:])), int(r[13])
		if w < 1 || h < 1 || w > 1024 || h > 1024 || bpp != 4 && bpp != 16 || size > 4*w*h+1024 {
			return broken("the calculator sent a picture of a kind this app does not know (%d x %d, %d bits)", w, h, bpp)
		}
		var data []byte
		for len(data) < size {
			if r, err = k.hear(k.slow); err != nil {
				return err
			}
			if len(r) < 2 {
				return broken("the picture stopped in the middle")
			}
			data = append(data, r[1:]...)
			progress(min(len(data), size), size)
		}
		pic = unpackScreen(data[:size], w, h, bpp)
		return nil
	})
	return
}

// unpackScreen undoes the packing: a count, then two pixels to repeat, or several pairs as they are.
func unpackScreen(in []byte, w, h, bpp int) *screenPic {
	pair := bpp / 4
	raw := make([]byte, 0, w*h*bpp/8)
	for len(in) > 1 && len(raw) < cap(raw) {
		n := int(int8(in[0]))
		in = in[1:]
		if n < 0 {
			m := min((1-n)*pair, len(in))
			raw = append(raw, in[:m]...)
			in = in[m:]
			continue
		}
		if len(in) < pair {
			break
		}
		for ; n >= 0; n-- {
			raw = append(raw, in[:pair]...)
		}
		in = in[pair:]
	}
	p := &screenPic{w, h, make([]uint32, w*h)}
	for i := range p.pix {
		if bpp == 4 {
			if i/2 < len(raw) {
				v := uint32(raw[i/2]>>(4*(1-i%2))) & 15
				p.pix[i] = v * 0x111111
			}
		} else if 2*i+1 < len(raw) {
			v := uint32(raw[2*i]) | uint32(raw[2*i+1])<<8
			r, g, b := v>>11, v>>5&63, v&31
			p.pix[i] = (r<<3|r>>2)<<16 | (g<<2|g>>4)<<8 | (b<<3 | b>>2)
		}
	}
	return p
}
