package tts

import (
	"crypto/sha256"
	"encoding/binary"
	"testing"
)

// simpleSha256 is a straightforward standard implementation for reference.
func simpleSha256(msg []byte) [32]byte {
	orig := uint64(len(msg)) * 8
	p := append(append([]byte{}, msg...), 0x80)
	for len(p)%64 != 56 {
		p = append(p, 0)
	}
	var lenbuf [8]byte
	binary.BigEndian.PutUint64(lenbuf[:], orig)
	p = append(p, lenbuf[:]...)

	h := [8]uint32{0x6A09E667, 0xBB67AE85, 0x3C6EF372, 0xA54FF53A, 0x510E527F, 0x9B05688C, 0x1F83D9AB, 0x5BE0CD19}
	for off := 0; off < len(p); off += 64 {
		var w [64]uint32
		for i := 0; i < 16; i++ {
			w[i] = binary.BigEndian.Uint32(p[off+i*4:])
		}
		for i := 16; i < 64; i++ {
			s0 := ((w[i-15]>>7)|(w[i-15]<<25)) ^ ((w[i-15]>>18)|(w[i-15]<<14)) ^ (w[i-15]>>3)
			s1 := ((w[i-2]>>17)|(w[i-2]<<15)) ^ ((w[i-2]>>19)|(w[i-2]<<13)) ^ (w[i-2]>>10)
			w[i] = w[i-16] + s0 + w[i-7] + s1
		}
		a, b, c, d, e, f, g, hh := h[0], h[1], h[2], h[3], h[4], h[5], h[6], h[7]
		for i := 0; i < 64; i++ {
			S1 := ((e>>6)|(e<<26)) ^ ((e>>11)|(e<<21)) ^ ((e>>25)|(e<<7))
			ch := (e & f) ^ (^e & g)
			t1 := hh + S1 + ch + sha256K[i] + w[i]
			S0 := ((a>>2)|(a<<30)) ^ ((a>>13)|(a<<19)) ^ ((a>>22)|(a<<10))
			maj := (a & b) ^ (a & c) ^ (b & c)
			t2 := S0 + maj
			a, b, c, d, e, f, g, hh = t1+t2, a, b, c, d+t1, e, f, g
		}
		h[0] += a
		h[1] += b
		h[2] += c
		h[3] += d
		h[4] += e
		h[5] += f
		h[6] += g
		h[7] += hh
	}
	var out [32]byte
	for i := 0; i < 8; i++ {
		binary.BigEndian.PutUint32(out[i*4:], h[i])
	}
	return out
}

func TestSimpleSha256Sanity(t *testing.T) {
	got := simpleSha256([]byte("abc"))
	want := sha256.Sum256([]byte("abc"))
	if [32]byte(got) != want {
		t.Fatalf("simple impl wrong: %X != %X", got, want)
	}
}

// verify the first 8 rounds of my unrolled group against a plain standard
// 8-round reference (full 8-register rotation each round).
func TestRoundsFirst8(t *testing.T) {
	msg := append([]byte("abc"), 0x80)
	for len(msg) < 56 {
		msg = append(msg, 0)
	}
	var lenbuf [8]byte
	binary.BigEndian.PutUint64(lenbuf[:], 24)
	msg = append(msg, lenbuf[:]...)
	var blk [64]uint32
	for i := 0; i < 16; i++ {
		blk[i] = binary.BigEndian.Uint32(msg[i*4:])
	}
	for j := 16; j < 64; j++ {
		blk[j] = sigma1(blk[j-2]) + blk[j-7] + sigma0(blk[j-15]) + blk[j-16]
	}

	ref := [8]uint32{0x6A09E667, 0xBB67AE85, 0x3C6EF372, 0xA54FF53A, 0x510E527F, 0x9B05688C, 0x1F83D9AB, 0x5BE0CD19}
	for i := 0; i < 8; i++ {
		oa, ob, oc, od, oe, of, og, oh := ref[0], ref[1], ref[2], ref[3], ref[4], ref[5], ref[6], ref[7]
		S1 := ((oe>>6)|(oe<<26)) ^ ((oe>>11)|(oe<<21)) ^ ((oe>>25)|(oe<<7))
		ch := (oe & of) ^ (^oe & og)
		t1 := oh + S1 + ch + sha256K[i] + blk[i]
		S0 := ((oa>>2)|(oa<<30)) ^ ((oa>>13)|(oa<<19)) ^ ((oa>>22)|(oa<<10))
		maj := (oa & ob) ^ (oa & oc) ^ (ob & oc)
		t2 := S0 + maj
		ref[0] = t1 + t2
		ref[1] = oa
		ref[2] = ob
		ref[3] = oc
		ref[4] = od + t1
		ref[5] = oe
		ref[6] = of
		ref[7] = og
	}

	st := [8]uint32{0x6A09E667, 0xBB67AE85, 0x3C6EF372, 0xA54FF53A, 0x510E527F, 0x9B05688C, 0x1F83D9AB, 0x5BE0CD19}
	roundsFirst8(&st, &sha256K, blk)

	for i := range st {
		if st[i] != ref[i] {
			t.Errorf("reg[%d]: mine %08X ref %08X", i, st[i], ref[i])
		}
	}
}

// roundsFirst8 runs exactly one unrolled 8-round group at index 0,
// transcribed from the Python reference.
func roundsFirst8(st *[8]uint32, k *[64]uint32, blk [64]uint32) {
	i := 0
	a, b, c, d, e, f, g, h := st[0], st[1], st[2], st[3], st[4], st[5], st[6], st[7]
	t1 := h + (r6(e) ^ r11(e) ^ r25(e)) + (g ^ (e & (f ^ g))) + k[i] + blk[i]
	t2 := (r2(a) ^ r13(a) ^ r22(a)) + ((a & b) | (c & (a | b)))
	d = d + t1
	h = t1 + t2
	t1 = g + (r6(d) ^ r11(d) ^ r25(d)) + (f ^ (d & (e ^ f))) + k[i+1] + blk[i+1]
	t2 = (r2(h) ^ r13(h) ^ r22(h)) + ((h & a) | (b & (h | a)))
	c = c + t1
	g = t1 + t2
	t1 = f + (r6(c) ^ r11(c) ^ r25(c)) + (e ^ (c & (d ^ e))) + k[i+2] + blk[i+2]
	t2 = (r2(g) ^ r13(g) ^ r22(g)) + ((g & h) | (a & (g | h)))
	b = b + t1
	f = t1 + t2
	t1 = e + (r6(b) ^ r11(b) ^ r25(b)) + (d ^ (b & (c ^ d))) + k[i+3] + blk[i+3]
	t2 = (r2(f) ^ r13(f) ^ r22(f)) + ((f & g) | (h & (f | g)))
	a = a + t1
	e = t1 + t2
	t1 = d + (r6(a) ^ r11(a) ^ r25(a)) + (c ^ (a & (b ^ c))) + k[i+4] + blk[i+4]
	t2 = (r2(e) ^ r13(e) ^ r22(e)) + ((e & f) | (g & (e | f)))
	h = h + t1
	d = t1 + t2
	t1 = c + (r6(h) ^ r11(h) ^ r25(h)) + (b ^ (h & (a ^ b))) + k[i+5] + blk[i+5]
	t2 = (r2(d) ^ r13(d) ^ r22(d)) + ((d & e) | (f & (d | e)))
	g = g + t1
	c = t1 + t2
	t1 = b + (r6(g) ^ r11(g) ^ r25(g)) + (a ^ (g & (h ^ a))) + k[i+6] + blk[i+6]
	t2 = (r2(c) ^ r13(c) ^ r22(c)) + ((c & d) | (e & (c | d)))
	f = f + t1
	b = t1 + t2
	t1 = a + (r6(f) ^ r11(f) ^ r25(f)) + (h ^ (f & (g ^ h))) + k[i+7] + blk[i+7]
	t2 = (r2(b) ^ r13(b) ^ r22(b)) + ((b & c) | (d & (b | c)))
	e = e + t1
	a = t1 + t2
	st[0], st[1], st[2], st[3], st[4], st[5], st[6], st[7] = a, b, c, d, e, f, g, h
}
