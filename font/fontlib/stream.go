// Package fontlib is a port of the parts of dompdf/php-font-lib that dompdf uses on TrueType fonts: parsing the
// tables, and the subsetter (setSubset, reduce, encode) whose output Cpdf embeds. The encoder reproduces
// php-font-lib byte for byte, quirks included, since the embedded font bytes are part of the PDF.
package fontlib

import "math"

// reader reads big-endian values from a font file, as BinaryStream does on the file: reads past the end give
// zero bytes, and offsets aren't bounded by the table being read.
type reader struct {
	data []byte
	pos  int
}

func (r *reader) seek(p int) { r.pos = p }

func (r *reader) read(n int) []byte {
	if n < 1 || r.pos >= len(r.data) || r.pos < 0 {
		if n > 0 {
			r.pos += n
		}
		return nil
	}
	end := min(r.pos+n, len(r.data))
	b := r.data[r.pos:end]
	r.pos += n
	return b
}

func (r *reader) u8() int {
	b := r.read(1)
	if len(b) < 1 {
		return 0
	}
	return int(b[0])
}

func (r *reader) i8() int {
	v := r.u8()
	if v >= 0x80 {
		v -= 0x100
	}
	return v
}

func (r *reader) u16() int {
	b := r.read(2)
	if len(b) < 2 {
		return 0
	}
	return int(b[0])<<8 | int(b[1])
}

func (r *reader) i16() int {
	v := r.u16()
	if v >= 0x8000 {
		v -= 0x10000
	}
	return v
}

func (r *reader) u32() int {
	b := r.read(4)
	if len(b) < 4 {
		return 0
	}
	return int(b[0])<<24 | int(b[1])<<16 | int(b[2])<<8 | int(b[3])
}

func (r *reader) u16s(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = r.u16()
	}
	return out
}

func (r *reader) i16s(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = r.i16()
	}
	return out
}

// fixed is BinaryStream::readFixed: the 16.16 value rounded to 4 decimals.
func (r *reader) fixed() float64 {
	d := r.i16()
	d2 := r.u16()
	return math.Round((float64(d)+float64(d2)/0x10000)*1e4) / 1e4
}

// writer is the output file: writes overwrite or extend at the position.
type writer struct {
	buf []byte
	pos int
}

func (w *writer) seek(p int) { w.pos = p }

func (w *writer) write(b []byte) int {
	if len(b) == 0 {
		return 0
	}
	if end := w.pos + len(b); end > len(w.buf) {
		if w.pos > len(w.buf) {
			w.buf = append(w.buf, make([]byte, w.pos-len(w.buf))...)
		}
		w.buf = append(w.buf[:w.pos], make([]byte, end-w.pos)...)
	}
	copy(w.buf[w.pos:], b)
	w.pos += len(b)
	return len(b)
}

func (w *writer) read(n int) []byte {
	if w.pos >= len(w.buf) || n < 1 {
		return nil
	}
	end := min(w.pos+n, len(w.buf))
	b := w.buf[w.pos:end]
	w.pos = end
	return b
}

// Integer writes keep the low bits, as pack() does.
func (w *writer) u8(v int) int  { return w.write([]byte{byte(v)}) }
func (w *writer) u16(v int) int { return w.write([]byte{byte(v >> 8), byte(v)}) }
func (w *writer) u32(v int) int {
	return w.write([]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)})
}

// fixed is BinaryStream::writeFixed.
func (w *writer) fixed(v float64) int {
	left := math.Floor(v)
	right := (v - left) * 0x10000
	return w.u16(int(int64(left))) + w.u16(int(int64(right)))
}
