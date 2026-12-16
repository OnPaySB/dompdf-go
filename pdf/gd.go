package pdf

// A small emulation of the parts of PHP's bundled GD that Cpdf runs PNG images through: loading a PNG
// (imagecreatefrompng), reading pixels, copying with alpha blending (imagecopy) and the colour model (7-bit
// alpha, 0 opaque and 127 transparent).

const (
	gdAlphaMax         = 127
	gdAlphaOpaque      = 0
	gdAlphaTransparent = 127
)

type gdImage struct {
	w, h        int
	trueColor   bool
	tpixels     []int32 // truecolor: alpha<<24 | r<<16 | g<<8 | b
	pixels      []uint8 // palette indices
	red         [256]int
	green       [256]int
	blue        [256]int
	alpha       [256]int
	open        [256]int
	colorsTotal int
	transparent int

	// imagealphablending and imagesavealpha (truecolor images built by the renderers)
	alphaBlending bool
	saveAlpha     bool
}

func gdTrueColorAlpha(r, g, b, a int) int32 { return int32(a<<24 | r<<16 | g<<8 | b) }

// gdCreatePalette is gdImageCreate(): a palette image with every color slot
// open (unused) and the pixels at index 0.
func gdCreatePalette(w, h int) *gdImage {
	im := &gdImage{w: w, h: h, pixels: make([]uint8, w*h), transparent: -1, colorsTotal: 0}
	for i := range im.open {
		im.open[i] = 1
	}
	return im
}

// setPalettePixel is gdImageSetPixel on a palette image (bounds checked).
func (im *gdImage) setPalettePixel(x, y, index int) {
	if x < 0 || y < 0 || x >= im.w || y >= im.h {
		return
	}
	im.pixels[y*im.w+x] = byte(index)
}

// setPixelNoBlend is gdImageSetPixel on a truecolor image without blending:
// the pixel is stored as is (bounds checked).
func (im *gdImage) setPixelNoBlend(x, y int, c int32) {
	if x < 0 || y < 0 || x >= im.w || y >= im.h {
		return
	}
	im.tpixels[y*im.w+x] = c
}

func gdGetAlpha(c int32) int { return int(c>>24) & 0x7F }
func gdGetRed(c int32) int   { return int(c>>16) & 0xFF }
func gdGetGreen(c int32) int { return int(c>>8) & 0xFF }
func gdGetBlue(c int32) int  { return int(c) & 0xFF }

// gdAlphaBlend is gdAlphaBlend() from libgd.
func gdAlphaBlend(dst, src int32) int32 {
	srcAlpha := gdGetAlpha(src)
	if srcAlpha == gdAlphaOpaque {
		return src
	}
	dstAlpha := gdGetAlpha(dst)
	if srcAlpha == gdAlphaTransparent {
		return dst
	}
	if dstAlpha == gdAlphaTransparent {
		return src
	}
	srcWeight := gdAlphaTransparent - srcAlpha
	dstWeight := (gdAlphaTransparent - dstAlpha) * srcAlpha / gdAlphaMax
	totWeight := srcWeight + dstWeight
	alpha := srcAlpha * dstAlpha / gdAlphaMax
	red := (gdGetRed(src)*srcWeight + gdGetRed(dst)*dstWeight) / totWeight
	green := (gdGetGreen(src)*srcWeight + gdGetGreen(dst)*dstWeight) / totWeight
	blue := (gdGetBlue(src)*srcWeight + gdGetBlue(dst)*dstWeight) / totWeight
	return int32(alpha<<24 + (red&0xFF)<<16 + (green&0xFF)<<8 + blue&0xFF)
}

// gdCreateFromPNG is imagecreatefrompng(): RGB, RGBA and grey+alpha images become truecolor, grey and palette
// images become palette images.
func gdCreateFromPNG(data []byte) *gdImage {
	p, err := decodePNG(data)
	if err != nil {
		return nil
	}
	im := &gdImage{w: p.w, h: p.h, transparent: -1}
	n := p.w * p.h
	s := p.samples
	switch p.colorType {
	case 2, 4, 6:
		im.trueColor = true
		im.tpixels = make([]int32, n)
		for i := 0; i < n; i++ {
			switch p.colorType {
			case 2:
				im.tpixels[i] = gdTrueColorAlpha(int(s[i*3]), int(s[i*3+1]), int(s[i*3+2]), 0)
			case 6:
				a := gdAlphaMax - int(s[i*4+3])>>1
				im.tpixels[i] = gdTrueColorAlpha(int(s[i*4]), int(s[i*4+1]), int(s[i*4+2]), a)
			case 4:
				g := int(s[i*2])
				a := gdAlphaMax - int(s[i*2+1])>>1
				im.tpixels[i] = gdTrueColorAlpha(g, g, g, a)
			}
		}
		if p.colorType == 2 && len(p.trns) >= 6 {
			if p.bitDepth == 16 {
				im.transparent = int(gdTrueColorAlpha(int(p.trns[0]), int(p.trns[2]), int(p.trns[4]), 0))
			} else {
				im.transparent = int(gdTrueColorAlpha(int(p.trns[1]), int(p.trns[3]), int(p.trns[5]), 0))
			}
		}
	case 0:
		im.pixels = s
		numPalette := 256
		if p.bitDepth < 8 {
			numPalette = 1 << p.bitDepth
			for i := 0; i < numPalette; i++ {
				j := 255 * i / (numPalette - 1)
				im.red[i], im.green[i], im.blue[i] = j, j, j
			}
		} else {
			for i := 0; i < 256; i++ {
				im.red[i], im.green[i], im.blue[i] = i, i, i
			}
		}
		im.colorsTotal = numPalette
		if len(p.trns) >= 2 {
			if p.bitDepth == 16 {
				im.transparent = int(p.trns[0])
			} else {
				im.transparent = int(p.trns[1])
			}
		}
	case 3:
		im.pixels = s
		num := len(p.plte) / 3
		for i := 0; i < num && i < 256; i++ {
			im.red[i], im.green[i], im.blue[i] = int(p.plte[i*3]), int(p.plte[i*3+1]), int(p.plte[i*3+2])
		}
		im.colorsTotal = num
		firstZero := true
		for i, t := range p.trns {
			if i >= 256 {
				break
			}
			im.alpha[i] = gdAlphaMax - int(t)>>1
			if t == 0 && firstZero {
				im.transparent = i
				firstZero = false
			}
		}
	}
	return im
}

// colorAt returns imagecolorat() and imagecolorsforindex() of a pixel: r, g, b and alpha.
func (im *gdImage) colorAt(i int) (r, g, b, a int) {
	if im.trueColor {
		c := im.tpixels[i]
		return gdGetRed(c), gdGetGreen(c), gdGetBlue(c), gdGetAlpha(c)
	}
	idx := im.pixels[i]
	return im.red[idx], im.green[idx], im.blue[idx], im.alpha[idx]
}

// copyTo is imagecopy($dst, $im, 0, 0, 0, 0, w, h) onto a truecolor image with alpha blending on: pixels of the
// transparent colour are skipped.
func (im *gdImage) copyTo(dst []int32) {
	n := im.w * im.h
	if im.trueColor {
		for i := 0; i < n; i++ {
			c := im.tpixels[i]
			if int(c) != im.transparent {
				dst[i] = gdAlphaBlend(dst[i], c)
			}
		}
		return
	}
	for i := 0; i < n; i++ {
		c := int(im.pixels[i])
		if c != im.transparent {
			dst[i] = gdAlphaBlend(dst[i], gdTrueColorAlpha(im.red[c], im.green[c], im.blue[c], im.alpha[c]))
		}
	}
}

// truecolorPNG writes a truecolor image as imagepng() does without saving alpha: RGB, with a tRNS chunk when a
// transparent colour is set.
func truecolorPNG(w, h int, pix []int32, transparent int) []byte {
	rgb := make([]byte, w*h*3)
	for i, c := range pix {
		rgb[i*3] = byte(c >> 16)
		rgb[i*3+1] = byte(c >> 8)
		rgb[i*3+2] = byte(c)
	}
	var trns []byte
	if transparent >= 0 {
		t := int32(transparent)
		trns = []byte{0, byte(gdGetRed(t)), 0, byte(gdGetGreen(t)), 0, byte(gdGetBlue(t))}
	}
	return encodePNG(w, h, 2, rgb, trns)
}
