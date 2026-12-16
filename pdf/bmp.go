package pdf

// A port of PHP's bundled GD BMP reader (ext/gd/libgd/gd_bmp.c,
// gdImageCreateFromBmpCtx) and of Helpers::imagecreatefrombmp (the fallback
// that runs when the native function fails), as imagecreatefrombmp() ends up
// doing.

import (
	"encoding/binary"
	"math"
)

// BMP compression constants (gd_bmp.c's BMP_BI_*).
const (
	bmpBI_RGB       = 0
	bmpBI_RLE8      = 1
	bmpBI_RLE4      = 2
	bmpBI_BITFIELDS = 3
	bmpBI_JPEG      = 4
	bmpBI_PNG       = 5
)

const (
	bmpRLECommand     = 0
	bmpRLEEndOfLine   = 0
	bmpRLEEndOfBitmap = 1
	bmpRLEDelta       = 2
)

// gdCreateFromBMP is imagecreatefrombmp(): the native GD reader first
// (gdImageCreateFromBmpCtx), and on failure Helpers::imagecreatefrombmp's
// fallback.
func gdCreateFromBMP(data []byte) *gdImage {
	if im := gdBmpNative(data); im != nil {
		return im
	}
	return gdBmpFallback(data)
}

// gdBmpNative is gdImageCreateFromBmpCtx.
func gdBmpNative(data []byte) *gdImage {
	r := &bmpReader{data: data}
	magic, ok := r.word()
	if !ok || magic != 0x4d42 {
		return nil
	}
	if _, ok := r.dword(); !ok {
		return nil
	}
	if _, ok := r.word(); !ok {
		return nil
	}
	if _, ok := r.word(); !ok {
		return nil
	}
	off, ok := r.dword()
	if !ok {
		return nil
	}

	infoLen, ok := r.dword()
	if !ok {
		return nil
	}
	var width, height int
	var numplanes, depth int
	var enctype, numcolors int
	topdown := false
	readFour := true
	switch infoLen {
	case 40, 108, 124: // BMP_WINDOWS_V3, V4, V5: all read as v3
		w, ok1 := r.signed32()
		h, ok2 := r.signed32()
		np, ok3 := r.word()
		d, ok4 := r.word()
		et, ok5 := r.signed32()
		if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
			return nil
		}
		if _, ok := r.dword(); !ok { // size
			return nil
		}
		if _, ok := r.dword(); !ok { // hres
			return nil
		}
		if _, ok := r.dword(); !ok { // vres
			return nil
		}
		nc, ok6 := r.dword()
		mc, ok7 := r.dword()
		if !ok6 || !ok7 {
			return nil
		}
		width, height, numplanes, depth, enctype = w, h, int(np), int(d), int(et)
		numcolors = int(nc)
		if height < 0 {
			topdown = true
			height = -height
		}
		if width <= 0 || height <= 0 || numplanes <= 0 || depth <= 0 || int(nc) < 0 || int(mc) < 0 {
			return nil
		}
		readFour = true
	case 12: // BMP_OS2_V1
		w, ok1 := r.word()
		h, ok2 := r.word()
		np, ok3 := r.word()
		d, ok4 := r.word()
		if !ok1 || !ok2 || !ok3 || !ok4 {
			return nil
		}
		width, height, numplanes, depth = int(int16(w)), int(int16(h)), int(np), int(d)
		numcolors = 1 << depth
		readFour = false
		if width <= 0 || height <= 0 || numplanes <= 0 || depth <= 0 || numcolors < 0 {
			return nil
		}
	case 64: // BMP_OS2_V2
		w, ok1 := r.signed32()
		h, ok2 := r.signed32()
		np, ok3 := r.word()
		d, ok4 := r.word()
		et, ok5 := r.signed32()
		if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 {
			return nil
		}
		if _, ok := r.dword(); !ok { // size
			return nil
		}
		if _, ok := r.dword(); !ok { // hres
			return nil
		}
		if _, ok := r.dword(); !ok { // vres
			return nil
		}
		nc, ok6 := r.dword()
		mc, ok7 := r.dword()
		if !ok6 || !ok7 {
			return nil
		}
		if !r.skip(24) {
			return nil
		}
		width, height, numplanes, depth, enctype = w, h, int(np), int(d), int(et)
		numcolors = int(nc)
		if height < 0 {
			topdown = true
			height = -height
		}
		if width <= 0 || height <= 0 || numplanes <= 0 || depth <= 0 || int(nc) < 0 || int(mc) < 0 {
			return nil
		}
		readFour = true
	default:
		return nil
	}

	var im *gdImage
	if depth >= 16 {
		im = gdCreateTrueColor(width, height)
	} else {
		im = gdCreatePalette(width, height)
	}
	if im == nil {
		return nil
	}

	var err bool
	switch depth {
	case 1:
		if enctype != bmpBI_RGB {
			err = true
		} else {
			err = bmpRead1bit(im, r, width, height, numcolors, topdown, readFour, int(off))
		}
	case 4:
		err = bmpRead4bit(im, r, width, height, numcolors, enctype, topdown, readFour, int(off))
	case 8:
		err = bmpRead8bit(im, r, width, height, numcolors, enctype, topdown, readFour, int(off))
	case 16, 24, 32:
		err = bmpReadDirect(im, r, width, height, depth, enctype, topdown, int(off))
	default:
		err = true
	}
	if err {
		return nil
	}
	return im
}

// bmpReader reads little-endian fields like gdIOCtx's gdGet* helpers.
type bmpReader struct {
	data []byte
	pos  int
}

func (r *bmpReader) word() (uint16, bool) {
	if r.pos+2 > len(r.data) {
		return 0, false
	}
	v := binary.LittleEndian.Uint16(r.data[r.pos:])
	r.pos += 2
	return v, true
}

func (r *bmpReader) dword() (uint32, bool) {
	if r.pos+4 > len(r.data) {
		return 0, false
	}
	v := binary.LittleEndian.Uint32(r.data[r.pos:])
	r.pos += 4
	return v, true
}

func (r *bmpReader) signed32() (int, bool) {
	v, ok := r.dword()
	return int(int32(v)), ok
}

func (r *bmpReader) byteAt() (int, bool) {
	if r.pos >= len(r.data) {
		return 0, false
	}
	v := r.data[r.pos]
	r.pos++
	return int(v), true
}

func (r *bmpReader) skip(n int) bool {
	if r.pos+n > len(r.data) {
		return false
	}
	r.pos += n
	return true
}

// bmpReadPalette is bmp_read_palette.
func bmpReadPalette(im *gdImage, r *bmpReader, count int, readFour bool) bool {
	for i := 0; i < count; i++ {
		b, ok1 := r.byteAt()
		g, ok2 := r.byteAt()
		red, ok3 := r.byteAt()
		if !ok1 || !ok2 || !ok3 {
			return true
		}
		if readFour {
			if _, ok := r.byteAt(); !ok {
				return true
			}
		}
		im.red[i] = red
		im.green[i] = g
		im.blue[i] = b
		im.open[i] = 1
	}
	return false
}

// bmpSeekData seeks to the pixel data offset when it is not next.
func bmpSeekData(r *bmpReader, off int) bool {
	if r.pos != off {
		if off < 0 || off > len(r.data) {
			return false
		}
		r.pos = off
	}
	return true
}

// bmpReadDirect is bmp_read_direct (16, 24 and 32 bits per pixel).
func bmpReadDirect(im *gdImage, r *bmpReader, width, height, depth, enctype int, topdown bool, off int) bool {
	switch enctype {
	case bmpBI_RGB:
	case bmpBI_BITFIELDS:
		// Bitfield compression isn't supported for 24-bit, and there is no
		// bitfield support at all
		return true
	case bmpBI_RLE8:
		if depth != 8 {
			return true
		}
	case bmpBI_RLE4:
		if depth != 4 {
			return true
		}
	case bmpBI_JPEG, bmpBI_PNG:
		return true
	default:
		return true
	}

	if !bmpSeekData(r, off) {
		return true
	}

	padding := (depth / 8 * width) % 4
	if padding != 0 {
		padding = 4 - padding
	}

	for ypos := 0; ypos < height; ypos++ {
		row := height - ypos - 1
		if topdown {
			row = ypos
		}
		for xpos := 0; xpos < width; xpos++ {
			var red, green, blue int
			if depth == 16 {
				v, ok := r.word()
				if !ok {
					return true
				}
				data := int(v)
				red = ((data & 0x7C00) >> 10) << 3
				green = ((data & 0x3E0) >> 5) << 3
				blue = (data & 0x1F) << 3
			} else if depth == 24 {
				b, ok1 := r.byteAt()
				g, ok2 := r.byteAt()
				rd, ok3 := r.byteAt()
				if !ok1 || !ok2 || !ok3 {
					return true
				}
				red, green, blue = rd, g, b
			} else {
				b, ok1 := r.byteAt()
				g, ok2 := r.byteAt()
				rd, ok3 := r.byteAt()
				a, ok4 := r.byteAt()
				if !ok1 || !ok2 || !ok3 || !ok4 {
					return true
				}
				_ = a // the alpha byte is read and dropped
				red, green, blue = rd, g, b
			}
			im.setPixelNoBlend(xpos, row, gdTrueColorAlpha(red, green, blue, 0))
		}
		if !r.skip(padding) {
			return true
		}
	}
	return false
}

// bmpRead1bit is bmp_read_1bit (BI_RGB only; the caller checks enctype).
func bmpRead1bit(im *gdImage, r *bmpReader, width, height, numcolors int, topdown, readFour bool, off int) bool {
	if numcolors == 0 {
		numcolors = 2
	} else if numcolors < 0 || numcolors > 2 {
		return true
	}
	if bmpReadPalette(im, r, numcolors, readFour) {
		return true
	}
	im.colorsTotal = numcolors
	if !bmpSeekData(r, off) {
		return true
	}

	padding := (width + 7) / 8 % 4
	if padding != 0 {
		padding = 4 - padding
	}

	for ypos := 0; ypos < height; ypos++ {
		row := height - ypos - 1
		if topdown {
			row = ypos
		}
		for xpos := 0; xpos < width; xpos += 8 {
			current, ok := r.byteAt()
			if !ok {
				return true
			}
			for bit := 0; bit < 8; bit++ {
				index := 0
				if (current & (0x80 >> bit)) != 0 {
					index = 1
				}
				if im.open[index] != 0 {
					im.open[index] = 0
				}
				im.setPalettePixel(xpos+bit, row, index)
				if xpos+bit >= width {
					break
				}
			}
		}
		if !r.skip(padding) {
			return true
		}
	}
	return false
}

// bmpRead4bit is bmp_read_4bit.
func bmpRead4bit(im *gdImage, r *bmpReader, width, height, numcolors, enctype int, topdown, readFour bool, off int) bool {
	if enctype != bmpBI_RGB && enctype != bmpBI_RLE4 {
		return true
	}
	if numcolors == 0 {
		numcolors = 16
	} else if numcolors < 0 || numcolors > 16 {
		return true
	}
	if bmpReadPalette(im, r, numcolors, readFour) {
		return true
	}
	im.colorsTotal = numcolors
	if !bmpSeekData(r, off) {
		return true
	}

	padding := int(math.Ceil(0.5*float64(width))) % 4
	if padding != 0 {
		padding = 4 - padding
	}

	switch enctype {
	case bmpBI_RGB:
		for ypos := 0; ypos < height; ypos++ {
			row := height - ypos - 1
			if topdown {
				row = ypos
			}
			for xpos := 0; xpos < width; xpos += 2 {
				current, ok := r.byteAt()
				if !ok {
					return true
				}
				index := (current >> 4) & 0x0f
				if im.open[index] != 0 {
					im.open[index] = 0
				}
				im.setPalettePixel(xpos, row, index)
				if xpos >= width {
					break
				}
				index = current & 0x0f
				if im.open[index] != 0 {
					im.open[index] = 0
				}
				im.setPalettePixel(xpos+1, row, index)
			}
			if !r.skip(padding) {
				return true
			}
		}
	case bmpBI_RLE4:
		return bmpReadRLE(im, r, width, height, 4)
	}
	return false
}

// bmpRead8bit is bmp_read_8bit.
func bmpRead8bit(im *gdImage, r *bmpReader, width, height, numcolors, enctype int, topdown, readFour bool, off int) bool {
	if enctype != bmpBI_RGB && enctype != bmpBI_RLE8 {
		return true
	}
	if numcolors == 0 {
		numcolors = 256
	} else if numcolors < 0 || numcolors > 256 {
		return true
	}
	if bmpReadPalette(im, r, numcolors, readFour) {
		return true
	}
	im.colorsTotal = numcolors
	if !bmpSeekData(r, off) {
		return true
	}

	padding := width % 4
	if padding != 0 {
		padding = 4 - padding
	}

	switch enctype {
	case bmpBI_RGB:
		for ypos := 0; ypos < height; ypos++ {
			row := height - ypos - 1
			if topdown {
				row = ypos
			}
			for xpos := 0; xpos < width; xpos++ {
				index, ok := r.byteAt()
				if !ok {
					return true
				}
				if im.open[index] != 0 {
					im.open[index] = 0
				}
				im.setPalettePixel(xpos, row, index)
			}
			if !r.skip(padding) {
				return true
			}
		}
	case bmpBI_RLE8:
		return bmpReadRLE(im, r, width, height, 8)
	}
	return false
}

// bmpReadRLE is bmp_read_rle (RLE4 and RLE8).
func bmpReadRLE(im *gdImage, r *bmpReader, width, height, depth int) bool {
	xpos, ypos := 0, 0
	pixelsPerByte := 8 / depth

	for ypos < height && xpos <= width {
		rleLength, ok1 := r.byteAt()
		rleData, ok2 := r.byteAt()
		if !ok1 || !ok2 {
			return true
		}
		row := height - ypos - 1

		if rleLength != bmpRLECommand {
			if im.open[rleData] != 0 {
				im.open[rleData] = 0
			}
			for i := 0; i < rleLength && xpos < width; {
				for j := 1; j <= pixelsPerByte && xpos < width && i < rleLength; j, xpos, i = j+1, xpos+1, i+1 {
					index := (rleData & (((1 << depth) - 1) << (8 - (j * depth)))) >> (8 - (j * depth))
					if im.open[index] != 0 {
						im.open[index] = 0
					}
					im.setPalettePixel(xpos, row, index)
				}
			}
		} else if rleData > 2 {
			// Uncompressed RLE needs to be even
			padding := 0
			for i := 0; i < rleData && xpos < width; i += pixelsPerByte {
				maxPixels := pixelsPerByte
				index, ok := r.byteAt()
				if !ok {
					return true
				}
				padding++
				if rleData-i < maxPixels {
					maxPixels = rleData - i
				}
				for j := 1; j <= maxPixels && xpos < width; j, xpos = j+1, xpos+1 {
					temp := (index >> (8 - (j * depth))) & ((1 << depth) - 1)
					if im.open[temp] != 0 {
						im.open[temp] = 0
					}
					im.setPalettePixel(xpos, row, temp)
				}
			}
			if padding%2 != 0 {
				if _, ok := r.byteAt(); !ok {
					return true
				}
			}
		} else if rleData == bmpRLEEndOfLine {
			xpos = 0
			ypos++
		} else if rleData == bmpRLEDelta {
			dx, ok1 := r.byteAt()
			dy, ok2 := r.byteAt()
			if !ok1 || !ok2 {
				return true
			}
			xpos += dx
			ypos += dy
		} else if rleData == bmpRLEEndOfBitmap {
			break
		}
	}
	return false
}

// gdBmpFallback is Helpers::imagecreatefrombmp: its own parser, which runs
// when the native GD function is missing or rejects the file. It keeps the
// quirks of the PHP code (partially filled images on truncated data).
func gdBmpFallback(data []byte) *gdImage {
	if len(data) < 14 {
		return nil
	}
	// read file header
	typ := int(binary.LittleEndian.Uint16(data[0:]))
	if typ != 19778 {
		return nil
	}
	fileSize := int(binary.LittleEndian.Uint32(data[2:]))
	offset := int(binary.LittleEndian.Uint32(data[10:]))
	pos := 14

	// read image header
	if pos+40 > len(data) {
		return nil
	}
	headerSize := int(binary.LittleEndian.Uint32(data[pos:]))
	width := int(binary.LittleEndian.Uint32(data[pos+4:]))
	height := int(binary.LittleEndian.Uint32(data[pos+8:]))
	planes := int(binary.LittleEndian.Uint16(data[pos+12:]))
	bits := int(binary.LittleEndian.Uint16(data[pos+14:]))
	compression := int(binary.LittleEndian.Uint32(data[pos+16:]))
	imageSize := int(binary.LittleEndian.Uint32(data[pos+20:]))
	colors := int(binary.LittleEndian.Uint32(data[pos+32:]))
	_ = planes
	bytesRead := 40
	pos += 40

	// read additional bitfield header
	rMask, gMask, bMask := 0, 0, 0
	haveMasks := false
	if compression == 3 {
		if pos+12 > len(data) {
			return nil
		}
		rMask = int(binary.LittleEndian.Uint32(data[pos:]))
		gMask = int(binary.LittleEndian.Uint32(data[pos+4:]))
		bMask = int(binary.LittleEndian.Uint32(data[pos+8:]))
		haveMasks = true
		bytesRead += 12
		pos += 12
	}
	_, _ = gMask, bMask

	// set bytes and padding
	metaBytes := float64(bits) / 8
	decal := 4 - (4 * ((float64(width) * metaBytes / 4) - math.Floor(float64(width)*metaBytes/4)))
	if decal == 4 {
		decal = 0
	}

	// obtain imagesize
	if imageSize < 1 {
		imageSize = fileSize - offset
		if imageSize < 1 {
			imageSize = len(data) - offset
			if imageSize < 1 {
				return nil
			}
		}
	}

	// calculate colors
	if colors == 0 {
		colors = int(math.Pow(2, float64(bits)))
	}

	// read color palette
	palette := map[int]int{}
	if bits < 16 {
		for i := 0; i < colors; i++ {
			if pos+4 > len(data) {
				// unpack() fails over a short read and the lookups below get
				// null, i.e. color 0; the remaining entries stay zero
				break
			}
			// unpack('l') is a signed 32-bit little-endian value
			palette[i] = int(int32(binary.LittleEndian.Uint32(data[pos:])))
			pos += 4
		}
		// in rare cases the color value is signed
		if palette[0] < 0 {
			for i := range palette {
				palette[i] += 16777216
			}
		}
	}

	// ignore extra bitmap headers
	if headerSize > bytesRead {
		if pos+headerSize-bytesRead > len(data) {
			return nil
		}
		pos += headerSize - bytesRead
	}

	// create gd image
	if width <= 0 || height <= 0 {
		return nil
	}
	im := gdCreateTrueColor(width, height)
	if im == nil {
		return nil
	}

	if pos > len(data) {
		pos = len(data)
	}
	pixelData := data[pos:]
	if len(pixelData) > imageSize {
		pixelData = pixelData[:imageSize]
	}

	// uncompress data
	switch compression {
	case 1:
		pixelData = rle8Decode(pixelData, width)
	case 2:
		pixelData = rle4Decode(pixelData, width)
	}

	p := 0.0
	y := height - 1

	// loop through the image data beginning with the lower left corner
	for y >= 0 {
		x := 0
		for x < width {
			var color int
			ok := true
			switch bits {
			case 32, 24:
				part := phpSubstr(pixelData, p, 3)
				if part == "" || part == "0" {
					// "has not enough data": return the partially filled image
					return im
				}
				color, ok = unpackV(part)
			case 16:
				part := phpSubstr(pixelData, p, 2)
				if part == "" || part == "0" {
					return im
				}
				v, ok16 := unpackV16(part)
				if !ok16 {
					ok = false
				} else if !haveMasks || rMask != 0xf800 {
					color = ((v&0x7c00)>>7)*65536 + ((v&0x03e0)>>2)*256 + ((v & 0x001f) << 3)
				} else {
					color = ((v&0xf800)>>8)*65536 + ((v&0x07e0)>>3)*256 + ((v & 0x001f) << 3)
				}
			case 8:
				part := phpSubstr(pixelData, p, 1)
				v, ok8 := unpackN1("\x00" + part)
				if !ok8 {
					ok = false
				} else {
					color = palette[v]
				}
			case 4:
				part := phpSubstr(pixelData, math.Floor(p), 1)
				v, ok4 := unpackN1("\x00" + part)
				if !ok4 {
					ok = false
				} else {
					if int(p*2)%2 == 0 {
						v >>= 4
					} else {
						v &= 0x0F
					}
					color = palette[v]
				}
			case 1:
				part := phpSubstr(pixelData, math.Floor(p), 1)
				v, ok1 := unpackN1("\x00" + part)
				if !ok1 {
					ok = false
				} else {
					switch int(p*8) % 8 {
					case 0:
						v >>= 7
					case 1:
						v = (v & 0x40) >> 6
					case 2:
						v = (v & 0x20) >> 5
					case 3:
						v = (v & 0x10) >> 4
					case 4:
						v = (v & 0x8) >> 3
					case 5:
						v = (v & 0x4) >> 2
					case 6:
						v = (v & 0x2) >> 1
					case 7:
						v = v & 0x1
					}
					color = palette[v]
				}
			default:
				return nil
			}
			// a failed unpack gives imagesetpixel's null color, i.e. 0
			if !ok {
				color = 0
			}
			im.tpixels[y*width+x] = gdTrueColorAlpha(color>>16&0xff, color>>8&0xff, color&0xff, 0)
			x++
			p += metaBytes
		}
		y--
		p += decal
	}
	return im
}

// phpSubstr is PHP's substr() on a byte string with a float offset (floored),
// and its truthiness is "" or "0" only.
func phpSubstr(data []byte, p float64, length int) string {
	start := int(p)
	if start < 0 {
		start += len(data)
	}
	if start >= len(data) {
		return ""
	}
	end := start + length
	if end > len(data) {
		end = len(data)
	}
	return string(data[start:end])
}

// unpackV is unpack('V', $part . chr(0)) over up to three bytes: false when
// there are fewer than three.
func unpackV(part string) (int, bool) {
	if len(part) < 3 {
		return 0, false
	}
	b := []byte{part[0], part[1], part[2], 0}
	return int(binary.LittleEndian.Uint32(b)), true
}

func unpackV16(part string) (int, bool) {
	if len(part) < 2 {
		return 0, false
	}
	return int(binary.LittleEndian.Uint16([]byte{part[0], part[1]})), true
}

// unpackN1 is unpack('n', chr(0) . $part) over up to one byte.
func unpackN1(part string) (int, bool) {
	if len(part) < 2 {
		return 0, false
	}
	return int(binary.BigEndian.Uint16([]byte{part[0], part[1]})), true
}

// rle8Decode is Helpers::rle8_decode.
func rle8Decode(data []byte, width int) []byte {
	lineWidth := width + (3 - (width-1)%4)
	var out []byte
	cnt := len(data)
	for i := 0; i < cnt; i++ {
		o := int(data[i])
		switch o {
		case 0: // ESCAPE
			i++
			if i >= cnt {
				return out
			}
			switch int(data[i]) {
			case 0: // NEW LINE
				padCnt := lineWidth - len(out)%lineWidth
				if padCnt < lineWidth {
					out = append(out, make([]byte, padCnt)...)
				}
			case 1: // END OF FILE
				padCnt := lineWidth - len(out)%lineWidth
				if padCnt < lineWidth {
					out = append(out, make([]byte, padCnt)...)
				}
				return out
			case 2: // DELTA
				i += 2
			default: // ABSOLUTE MODE
				num := int(data[i])
				for j := 0; j < num; j++ {
					i++
					if i >= cnt {
						return out
					}
					out = append(out, data[i])
				}
				if num%2 != 0 {
					i++
				}
			}
		default:
			i++
			if i >= cnt {
				return out
			}
			out = append(out, make([]byte, o)...)
			for j := len(out) - o; j < len(out); j++ {
				out[j] = data[i]
			}
		}
	}
	return out
}

// rle4Decode is Helpers::rle4_decode.
func rle4Decode(data []byte, width int) []byte {
	w := int(math.Floor(float64(width)/2)) + width%2
	lineWidth := w + (3 - int(math.Floor(float64(width-1)/2))%4)
	var pixels []byte
	cnt := len(data)
	c := 0
	for i := 0; i < cnt; i++ {
		o := int(data[i])
		switch o {
		case 0: // ESCAPE
			i++
			if i >= cnt {
				goto done
			}
			switch int(data[i]) {
			case 0: // NEW LINE
				for len(pixels)%lineWidth != 0 {
					pixels = append(pixels, 0)
				}
			case 1: // END OF FILE
				for len(pixels)%lineWidth != 0 {
					pixels = append(pixels, 0)
				}
				goto done
			case 2: // DELTA
				i += 2
			default: // ABSOLUTE MODE
				num := int(data[i])
				for j := 0; j < num; j++ {
					if j%2 == 0 {
						i++
						if i >= cnt {
							goto done
						}
						c = int(data[i])
						pixels = append(pixels, byte((c&240)>>4))
					} else {
						pixels = append(pixels, byte(c&15))
					}
				}
				if num%2 == 0 {
					i++
				}
			}
		default:
			i++
			if i >= cnt {
				goto done
			}
			c = int(data[i])
			for j := 0; j < o; j++ {
				if j%2 == 0 {
					pixels = append(pixels, byte((c&240)>>4))
				} else {
					pixels = append(pixels, byte(c&15))
				}
			}
		}
	}

done:
	if len(pixels)%2 != 0 {
		pixels = append(pixels, 0)
	}
	var out []byte
	cnt = len(pixels) / 2
	for i := 0; i < cnt; i++ {
		out = append(out, byte(16*pixels[2*i]+pixels[2*i+1]))
	}
	return out
}
