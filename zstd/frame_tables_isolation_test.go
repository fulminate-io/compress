// Copyright 2019+ Klaus Post. All rights reserved.
// License information can be found in the LICENSE file.

package zstd_test

import (
	"bytes"
	"io"
	"testing"

	"github.com/klauspost/compress/huff0"
	"github.com/klauspost/compress/zstd"
)

// frameOf is a frame (no content size, 1 KiB window, no checksum) holding one
// last compressed block whose content is body.
func frameOf(body []byte) []byte {
	f := []byte{0x28, 0xb5, 0x2f, 0xfd, 0x00, 0x00}
	bh := 1 | 2<<1 | len(body)<<3
	f = append(f, byte(bh), byte(bh>>8), byte(bh>>16))
	return append(f, body...)
}

// literalsOnly is a block body of one literals section of litType (2 compressed,
// 3 treeless; single stream, 10-bit sizes) regenerating regen bytes from comp,
// and no sequences.
func literalsOnly(litType, regen int, comp []byte) []byte {
	n := regen | len(comp)<<10
	b := []byte{byte(litType | (n&0xf)<<4), byte(n >> 4), byte(n >> 12)}
	b = append(b, comp...)
	return append(b, 0)
}

// TestAFrameIsNeverDecodedWithTheTablesOfTheFrameBeforeIt: a frame whose first
// block reuses a Huffman literal table (treeless) or sequence tables (repeat)
// has no table to reuse, so the decode fails, even right after a frame that
// built those tables, through DecodeAll and through a stream.
func TestAFrameIsNeverDecodedWithTheTablesOfTheFrameBeforeIt(t *testing.T) {
	lit := bytes.Repeat([]byte("aaaaaaabbbbccd"), 40)[:500]
	var s huff0.Scratch
	if _, _, err := huff0.Compress1X(lit, &s); err != nil {
		t.Fatal(err)
	}
	withTable := frameOf(literalsOnly(2, len(lit), append(append([]byte{}, s.OutTable...), s.OutData...)))
	treeless := frameOf(literalsOnly(3, len(lit), s.OutData))
	// Four raw literals "abcd" and one sequence: literal length 4, offset code
	// 0 (repeat offset 1), match length 3, with RLE tables, then the same with
	// every table in repeat mode.
	seqBlock := func(modes byte, rle ...byte) []byte {
		b := append([]byte{4 << 3}, "abcd"...)
		b = append(b, 1, modes)
		b = append(b, rle...)
		return append(b, 0x01)
	}
	withSeqTables := frameOf(seqBlock(0x54, 4, 0, 0))
	repeatSeq := frameOf(seqBlock(0xfc))
	cases := []struct {
		name          string
		first, second []byte
		want          []byte
	}{
		{"Huffman literal table", withTable, treeless, lit},
		{"sequence tables", withSeqTables, repeatSeq, []byte("abcdddd")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for _, conc := range []int{1, 4} {
				dec, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(conc))
				if err != nil {
					t.Fatal(err)
				}
				got, err := dec.DecodeAll(c.first, nil)
				if err != nil || !bytes.Equal(got, c.want) {
					t.Fatalf("control: the first frame decodes (%v)", err)
				}
				if got, err := dec.DecodeAll(c.second, nil); err == nil {
					t.Errorf("concurrency %d: DecodeAll of the second frame after the first returned %d bytes and no error", conc, len(got))
				}
				if got, err := dec.DecodeAll(append(append([]byte{}, c.first...), c.second...), nil); err == nil {
					t.Errorf("concurrency %d: DecodeAll of both frames returned %d bytes and no error", conc, len(got))
				}
				if err := dec.Reset(bytes.NewReader(append(append([]byte{}, c.first...), c.second...))); err != nil {
					t.Fatal(err)
				}
				if got, err := io.ReadAll(dec); err == nil {
					t.Errorf("concurrency %d: a stream of both frames read %d bytes and no error", conc, len(got))
				}
				dec.Close()
			}
		})
	}
}
