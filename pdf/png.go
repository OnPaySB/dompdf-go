package pdf

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"io"
)

// pngImage is a decoded PNG, with the samples as libpng hands them to GD: one entry per channel, 16-bit
// samples cut to their high byte, sub-byte samples unpacked, interlacing undone.
type pngImage struct {
	w, h      int
	bitDepth  int
	colorType int
	interlace int
	channels  int
	samples   []byte // w*h*channels
	plte      []byte
	trns      []byte
}

var errPNG = errors.New("pdf: invalid PNG")

func pngChannels(ct int) int {
	switch ct {
	case 0, 3:
		return 1
	case 2:
		return 3
	case 4:
		return 2
	case 6:
		return 4
	}
	return 0
}

// decodePNG decodes a PNG file.
func decodePNG(data []byte) (*pngImage, error) {
	if len(data) < 8 || string(data[:8]) != "\x89PNG\r\n\x1a\n" {
		return nil, errPNG
	}
	im := &pngImage{}
	var idat []byte
	haveHeader := false
	for p := 8; p+8 <= len(data); {
		n := int(binary.BigEndian.Uint32(data[p:]))
		typ := string(data[p+4 : p+8])
		if n < 0 || p+12+n > len(data) {
			break
		}
		body := data[p+8 : p+8+n]
		switch typ {
		case "IHDR":
			if n < 13 {
				return nil, errPNG
			}
			im.w = int(binary.BigEndian.Uint32(body))
			im.h = int(binary.BigEndian.Uint32(body[4:]))
			im.bitDepth = int(body[8])
			im.colorType = int(body[9])
			im.interlace = int(body[12])
			haveHeader = true
		case "PLTE":
			im.plte = body
		case "tRNS":
			im.trns = body
		case "IDAT":
			idat = append(idat, body...)
		case "IEND":
			p = len(data)
			continue
		}
		p += n + 12
	}
	im.channels = pngChannels(im.colorType)
	if !haveHeader || im.channels == 0 || im.w <= 0 || im.h <= 0 {
		return nil, errPNG
	}
	zr, err := zlib.NewReader(bytes.NewReader(idat))
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(zr)
	if err != nil && len(raw) == 0 {
		return nil, err
	}
	im.samples = make([]byte, im.w*im.h*im.channels)
	if im.interlace == 0 {
		if _, err := im.decodePass(raw, 0, 0, 1, 1); err != nil {
			return nil, err
		}
		return im, nil
	}
	passes := [7][4]int{{0, 0, 8, 8}, {4, 0, 8, 8}, {0, 4, 4, 8}, {2, 0, 4, 4}, {0, 2, 2, 4}, {1, 0, 2, 2}, {0, 1, 1, 2}}
	for _, ps := range passes {
		n, err := im.decodePass(raw, ps[0], ps[1], ps[2], ps[3])
		if err != nil {
			return nil, err
		}
		raw = raw[n:]
	}
	return im, nil
}

// decodePass unfilters one (Adam7) pass and stores its samples; it returns the bytes used.
func (im *pngImage) decodePass(raw []byte, x0, y0, dx, dy int) (int, error) {
	pw := (im.w - x0 + dx - 1) / dx
	ph := (im.h - y0 + dy - 1) / dy
	if pw <= 0 || ph <= 0 {
		return 0, nil
	}
	bitsPP := im.bitDepth * im.channels
	rowBytes := (pw*bitsPP + 7) / 8
	bpp := max(1, bitsPP/8)
	need := ph * (rowBytes + 1)
	if len(raw) < need {
		return 0, errPNG
	}
	prev := make([]byte, rowBytes)
	cur := make([]byte, rowBytes)
	for y := 0; y < ph; y++ {
		line := raw[y*(rowBytes+1) : (y+1)*(rowBytes+1)]
		copy(cur, line[1:])
		unfilter(line[0], cur, prev, bpp)
		im.storeRow(cur, y0+y*dy, x0, dx, pw)
		prev, cur = cur, prev
	}
	return need, nil
}

func unfilter(ft byte, cur, prev []byte, bpp int) {
	switch ft {
	case 1:
		for i := bpp; i < len(cur); i++ {
			cur[i] += cur[i-bpp]
		}
	case 2:
		for i := range cur {
			cur[i] += prev[i]
		}
	case 3:
		for i := range cur {
			var left int
			if i >= bpp {
				left = int(cur[i-bpp])
			}
			cur[i] += byte((left + int(prev[i])) / 2)
		}
	case 4:
		for i := range cur {
			var a, c int
			if i >= bpp {
				a, c = int(cur[i-bpp]), int(prev[i-bpp])
			}
			b := int(prev[i])
			p := a + b - c
			pa, pb, pc := abs(p-a), abs(p-b), abs(p-c)
			switch {
			case pa <= pb && pa <= pc:
				cur[i] += byte(a)
			case pb <= pc:
				cur[i] += byte(b)
			default:
				cur[i] += byte(c)
			}
		}
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func (im *pngImage) storeRow(row []byte, y, x0, dx, pw int) {
	ch := im.channels
	switch im.bitDepth {
	case 8:
		for i := 0; i < pw; i++ {
			copy(im.samples[(y*im.w+x0+i*dx)*ch:], row[i*ch:(i+1)*ch])
		}
	case 16:
		for i := 0; i < pw; i++ {
			for c := 0; c < ch; c++ {
				im.samples[(y*im.w+x0+i*dx)*ch+c] = row[(i*ch+c)*2]
			}
		}
	default: // 1, 2, 4 bits, one channel
		bd := uint(im.bitDepth)
		mask := byte(1<<bd - 1)
		for i := 0; i < pw; i++ {
			bit := uint(i) * bd
			v := row[bit/8] >> (8 - bd - bit%8) & mask
			im.samples[y*im.w+x0+i*dx] = v
		}
	}
}

// encodePNG writes an 8-bit PNG of colour type 0 (grey) or 2 (RGB), with an optional tRNS chunk.
func encodePNG(w, h, colorType int, pix []byte, trns []byte) []byte {
	ch := pngChannels(colorType)
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr, uint32(w))
	binary.BigEndian.PutUint32(ihdr[4:], uint32(h))
	ihdr[8] = 8
	ihdr[9] = byte(colorType)
	writeChunk(&b, "IHDR", ihdr)
	if trns != nil {
		writeChunk(&b, "tRNS", trns)
	}
	writeChunk(&b, "IDAT", pngIDAT(w, h, ch, pix))
	writeChunk(&b, "IEND", nil)
	return b.Bytes()
}

// encodePNGPalette writes a palette PNG of the given bit depth (1, 2, 4 or
// 8), with the rows packed tightly as libpng writes them.
func encodePNGPalette(w, h, bitDepth int, pix []byte, palette, trns []byte) []byte {
	var b bytes.Buffer
	b.WriteString("\x89PNG\r\n\x1a\n")
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr, uint32(w))
	binary.BigEndian.PutUint32(ihdr[4:], uint32(h))
	ihdr[8] = byte(bitDepth)
	ihdr[9] = 3
	writeChunk(&b, "IHDR", ihdr)
	writeChunk(&b, "PLTE", palette)
	if trns != nil {
		writeChunk(&b, "tRNS", trns)
	}
	rowBytes := (w*bitDepth + 7) / 8
	writeChunk(&b, "IDAT", pngIDAT(rowBytes, h, 1, pix))
	writeChunk(&b, "IEND", nil)
	return b.Bytes()
}

func writeChunk(b *bytes.Buffer, typ string, body []byte) {
	var hdr [8]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(body)))
	copy(hdr[4:], typ)
	b.Write(hdr[:])
	b.Write(body)
	crc := crc32.NewIEEE()
	crc.Write(hdr[4:])
	crc.Write(body)
	var sum [4]byte
	binary.BigEndian.PutUint32(sum[:], crc.Sum32())
	b.Write(sum[:])
}

// pngIDAT filters the rows (choosing per row the filter with the smallest sum of absolute values, as libpng
// does) and compresses them.
func pngIDAT(w, h, ch int, pix []byte) []byte {
	rowBytes := w * ch
	filtered := make([]byte, 0, h*(rowBytes+1))
	prev := make([]byte, rowBytes)
	var cand [5][]byte
	for i := range cand {
		cand[i] = make([]byte, rowBytes)
	}
	for y := 0; y < h; y++ {
		cur := pix[y*rowBytes : (y+1)*rowBytes]
		best, bestSum := 0, -1
		for ft := 0; ft < 5; ft++ {
			out := cand[ft]
			sum := 0
			for i := 0; i < rowBytes; i++ {
				var a, c int
				if i >= ch {
					a, c = int(cur[i-ch]), int(prev[i-ch])
				}
				b := int(prev[i])
				x := int(cur[i])
				var v byte
				switch ft {
				case 0:
					v = byte(x)
				case 1:
					v = byte(x - a)
				case 2:
					v = byte(x - b)
				case 3:
					v = byte(x - (a+b)/2)
				case 4:
					p := a + b - c
					pa, pb, pc := abs(p-a), abs(p-b), abs(p-c)
					pred := c
					if pa <= pb && pa <= pc {
						pred = a
					} else if pb <= pc {
						pred = b
					}
					v = byte(x - pred)
				}
				out[i] = v
				sum += abs(int(int8(v)))
				if bestSum >= 0 && sum >= bestSum {
					break
				}
			}
			if bestSum < 0 || sum < bestSum {
				best, bestSum = ft, sum
			}
		}
		filtered = append(filtered, byte(best))
		filtered = append(filtered, cand[best]...)
		prev = cur
	}
	return gzcompress(filtered)
}

// directPNG reports whether a PNG can be embedded with its own compressed
// data instead of dompdf's GD round trip (decode, flatten onto white or split
// off an alpha mask, re-encode), with the same rendered pixels. It must be
// opaque (grey or RGB without tRNS, or a palette without tRNS), not
// interlaced, at most 8 bits per sample, and intact as GD would read it: every
// chunk's CRC right, the image data inflating to exactly the rows the header
// promises with valid filter bytes, and every palette index inside the
// palette. Anything else keeps the GD path, so broken files behave as before.
//
// Same pixels: GD reads these images without gamma or colour management, as
// the PDF image does; its grey levels for 1, 2 and 4 bits (255·i/(2^bits−1))
// are PDF's linear decoding of the same samples; flattening onto white and an
// all-opaque soft mask change nothing without transparency. This deliberately
// departs from dompdf's image objects (which already differ between its GD
// and Imagick paths; see PLAN.md).
func directPNG(data []byte) bool {
	if len(data) < 8 || string(data[:8]) != "\x89PNG\r\n\x1a\n" {
		return false
	}
	var w, h, depth, colorType int
	var plte, idat []byte
	haveHeader, haveEnd := false, false
	for p := 8; !haveEnd; {
		if p+12 > len(data) {
			return false
		}
		n := int(binary.BigEndian.Uint32(data[p:]))
		if n < 0 || n > len(data)-p-12 {
			return false
		}
		if crc32.ChecksumIEEE(data[p+4:p+8+n]) != binary.BigEndian.Uint32(data[p+8+n:]) {
			return false
		}
		body := data[p+8 : p+8+n]
		switch string(data[p+4 : p+8]) {
		case "IHDR":
			if haveHeader || p != 8 || n != 13 || body[10] != 0 || body[11] != 0 || body[12] != 0 {
				return false
			}
			w = int(binary.BigEndian.Uint32(body))
			h = int(binary.BigEndian.Uint32(body[4:]))
			depth, colorType = int(body[8]), int(body[9])
			haveHeader = true
		case "PLTE":
			if plte != nil {
				return false
			}
			plte = body
		case "tRNS":
			return false
		case "IDAT":
			idat = append(idat, body...)
		case "IEND":
			haveEnd = true
		}
		p += n + 12
	}
	if !haveHeader || w <= 0 || h <= 0 || w > 1<<20 || h > 1<<20 {
		return false
	}
	channels := 1
	switch colorType {
	case 0:
		if plte != nil || depth != 1 && depth != 2 && depth != 4 && depth != 8 {
			return false
		}
	case 2:
		// a suggested palette would make addPngFromBuf write an Indexed image
		if plte != nil || depth != 8 {
			return false
		}
		channels = 3
	case 3:
		if len(plte) == 0 || len(plte)%3 != 0 || len(plte) > 768 || depth != 1 && depth != 2 && depth != 4 && depth != 8 {
			return false
		}
	default:
		return false
	}
	zr, err := zlib.NewReader(bytes.NewReader(idat))
	if err != nil {
		return false
	}
	rowBytes := (w*depth*channels + 7) / 8
	want := h * (rowBytes + 1)
	raw := make([]byte, want+1)
	got, err := io.ReadFull(zr, raw)
	if got != want || err != io.ErrUnexpectedEOF {
		return false // short, or more data than the rows
	}
	if _, err := zr.Read(raw[:1]); err != io.EOF {
		return false // the checksum is verified at the end
	}
	for y := 0; y < h; y++ {
		if raw[y*(rowBytes+1)] > 4 {
			return false
		}
	}
	if colorType == 3 && len(plte)/3 < 1<<depth {
		im, err := decodePNG(data)
		if err != nil {
			return false
		}
		entries := byte(len(plte)/3 - 1)
		for _, v := range im.samples {
			if v > entries {
				return false
			}
		}
	}
	return true
}

// directPNGPossible is directPNG's cheap first look: the header's colour
// type, bit depth and interlacing, and the chunk list for tRNS, without
// checksums or inflating. False means directPNG would be false too.
func directPNGPossible(data []byte) bool {
	if len(data) < 33 || string(data[:8]) != "\x89PNG\r\n\x1a\n" || string(data[12:16]) != "IHDR" {
		return false
	}
	depth, colorType, interlace := data[24], data[25], data[28]
	if depth > 8 || interlace != 0 || colorType != 0 && colorType != 2 && colorType != 3 {
		return false
	}
	for p := 8; p+8 <= len(data); {
		n := int(binary.BigEndian.Uint32(data[p:]))
		switch string(data[p+4 : p+8]) {
		case "tRNS":
			return false
		case "IDAT", "IEND":
			return true // tRNS must come before IDAT
		}
		if n < 0 || n > len(data)-p-12 {
			return false
		}
		p += n + 12
	}
	return false
}
