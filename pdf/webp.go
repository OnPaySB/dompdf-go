package pdf

// A port of PHP's bundled GD WebP reader (ext/gd/libgd/gd_webp.c,
// gdImageCreateFromWebpCtx): WebPDecodeARGB with libwebp's fancy chroma
// upsampling and BT.601 fixed-point YUV->RGB conversion. The VP8 bitstream
// is decoded by golang.org/x/image/webp (spec-exact), and the conversion
// steps that GD gets from libwebp are ported here so the pixels match.

import (
	"bytes"
	"image"

	xwebp "golang.org/x/image/webp"
)

// gdCreateFromWebP is imagecreatefromwebp(): a truecolor image with the
// 7-bit alpha channel of GD and savealpha set.
func gdCreateFromWebP(data []byte) *gdImage {
	img, err := xwebp.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	b := img.Bounds()
	im := gdCreateTrueColor(b.Dx(), b.Dy())
	if im == nil {
		return nil
	}
	im.saveAlpha = true

	switch src := img.(type) {
	case *image.YCbCr:
		// Lossy VP8: WebPDecodeARGB's fancy upsampling + VP8YuvToRgba
		w, h := b.Dx(), b.Dy()
		y, u, v := webpPlanes(src)
		rgb := webpFancyUpsample(y, w, h, u, v)
		for i := 0; i < w*h; i++ {
			im.tpixels[i] = gdTrueColorAlpha(int(rgb[i*3]), int(rgb[i*3+1]), int(rgb[i*3+2]), 0)
		}
	case *image.NYCbCrA:
		// Lossy VP8 with an alpha plane
		w, h := b.Dx(), b.Dy()
		y, u, v := webpPlanes(&src.YCbCr)
		rgb := webpFancyUpsample(y, w, h, u, v)
		for row := 0; row < h; row++ {
			for x := 0; x < w; x++ {
				a := src.A[src.AOffset(b.Min.X+x, b.Min.Y+row)]
				i := row*w + x
				im.tpixels[i] = gdTrueColorAlpha(int(rgb[i*3]), int(rgb[i*3+1]), int(rgb[i*3+2]), gdAlphaMax-int(a)>>1)
			}
		}
	case *image.NRGBA:
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				c := src.NRGBAAt(b.Min.X+x, b.Min.Y+y)
				a := gdAlphaMax - int(c.A)>>1
				im.tpixels[y*b.Dx()+x] = gdTrueColorAlpha(int(c.R), int(c.G), int(c.B), a)
			}
		}
	default:
		for y := 0; y < b.Dy(); y++ {
			for x := 0; x < b.Dx(); x++ {
				r, g, bl, _ := img.At(b.Min.X+x, b.Min.Y+y).RGBA()
				im.tpixels[y*b.Dx()+x] = gdTrueColorAlpha(int(r>>8), int(g>>8), int(bl>>8), 0)
			}
		}
	}
	return im
}

// webpPlanes extracts the (packed) luma and chroma planes of a decoded VP8
// frame.
func webpPlanes(src *image.YCbCr) (y, u, v []byte) {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	uvW := (w + 1) / 2
	uvH := (h + 1) / 2
	y = make([]byte, w*h)
	u = make([]byte, uvW*uvH)
	v = make([]byte, uvW*uvH)
	for row := 0; row < h; row++ {
		copy(y[row*w:(row+1)*w], src.Y[src.YOffset(b.Min.X, b.Min.Y+row):src.YOffset(b.Min.X, b.Min.Y+row)+w])
	}
	for yy := 0; yy < uvH; yy++ {
		for x := 0; x < uvW; x++ {
			i := src.COffset(b.Min.X+2*x, b.Min.Y+2*yy)
			u[yy*uvW+x] = src.Cb[i]
			v[yy*uvW+x] = src.Cr[i]
		}
	}
	return y, u, v
}

// webpFancyUpsample is libwebp's EmitFancyRGB with the C upsampler: the
// chroma of a 4:2:0 VP8 frame is interpolated to full resolution and
// converted to RGB. y is the luma plane (w*h), u and v the chroma planes
// (uvW*uvH). The RGB output is interleaved.
func webpFancyUpsample(y []byte, w, h int, u, v []byte) []byte {
	uvW := (w + 1) / 2
	uvH := (h + 1) / 2
	uvRow := func(plane []byte, row int) []byte {
		if row >= uvH {
			row = uvH - 1
		}
		if row < 0 {
			row = 0
		}
		return plane[row*uvW : (row+1)*uvW]
	}
	yRow := func(row int) []byte { return y[row*w : (row+1)*w] }

	out := make([]byte, w*h*3)
	dst := func(row int) []byte { return out[row*w*3 : (row+1)*w*3] }

	// The rows are emitted in pairs around the chroma rows, exactly as
	// EmitFancyRGB does: row 0 mirrors chroma row 0, then the pair (2k+1,
	// 2k+2) interpolates chroma rows k and k+1, and for an even height the
	// last row mirrors the last chroma row
	webpUpsamplePair(yRow(0), nil, uvRow(u, 0), uvRow(v, 0), uvRow(u, 0), uvRow(v, 0), dst(0), nil, w)
	for k := 0; ; k++ {
		top := 2*k + 1
		bot := 2*k + 2
		if bot >= h {
			break
		}
		webpUpsamplePair(yRow(top), yRow(bot), uvRow(u, k), uvRow(v, k), uvRow(u, k+1), uvRow(v, k+1), dst(top), dst(bot), w)
	}
	if h%2 == 0 {
		last := h - 1
		k := (last - 1) / 2
		if last == 0 {
			k = 0
		}
		webpUpsamplePair(yRow(last), nil, uvRow(u, k), uvRow(v, k), uvRow(u, k), uvRow(v, k), dst(last), nil, w)
	}
	return out
}

// webpUpsamplePair is libwebp's UPSAMPLE_FUNC (UpsampleRgbLinePair_C): the
// fancy chroma interpolation over a quad of chroma samples with VP8YuvToRgb.
func webpUpsamplePair(topY, botY, topU, topV, curU, curV []byte, topDst, botDst []byte, len_ int) {
	loadUV := func(u, v []byte, i int) uint32 {
		if i >= len(u) {
			i = len(u) - 1
		}
		return uint32(u[i]) | uint32(v[i])<<16
	}
	write := func(dst []byte, off int, yv byte, uv0 uint32) {
		if dst == nil {
			return
		}
		r, g, b := webpYUVToRGB(yv, byte(uv0&0xff), byte(uv0>>16))
		dst[off*3] = r
		dst[off*3+1] = g
		dst[off*3+2] = b
	}

	lastPixelPair := (len_ - 1) >> 1
	tlUV := loadUV(topU, topV, 0) // top-left sample
	lUV := loadUV(curU, curV, 0)  // left sample

	// Special case for first column
	uv0 := (3*tlUV + lUV + 0x00020002) >> 2
	write(topDst, 0, topY[0], uv0)
	if botY != nil {
		uv0 := (3*lUV + tlUV + 0x00020002) >> 2
		write(botDst, 0, botY[0], uv0)
	}

	for x := 1; x <= lastPixelPair; x++ {
		tUV := loadUV(topU, topV, x) // top sample
		uv := loadUV(curU, curV, x)  // sample
		avg := tlUV + tUV + lUV + uv + 0x00080008
		diag12 := (avg + 2*(tUV+lUV)) >> 3
		diag03 := (avg + 2*(tlUV+uv)) >> 3
		{
			uv0 := (diag12 + tlUV) >> 1
			uv1 := (diag03 + tUV) >> 1
			write(topDst, 2*x-1, topY[2*x-1], uv0)
			write(topDst, 2*x-0, topY[2*x-0], uv1)
		}
		if botY != nil {
			uv0 := (diag03 + lUV) >> 1
			uv1 := (diag12 + uv) >> 1
			write(botDst, 2*x-1, botY[2*x-1], uv0)
			write(botDst, 2*x+0, botY[2*x+0], uv1)
		}
		tlUV = tUV
		lUV = uv
	}

	if len_&1 == 0 {
		{
			uv0 := (3*tlUV + lUV + 0x00020002) >> 2
			write(topDst, len_-1, topY[len_-1], uv0)
		}
		if botY != nil {
			uv0 := (3*lUV + tlUV + 0x00020002) >> 2
			write(botDst, len_-1, botY[len_-1], uv0)
		}
	}
}

// webpYUVToRGB is libwebp's VP8YuvToRgb (BT.601 limited range, 6-bit fixed
// point).
func webpYUVToRGB(y, u, v byte) (byte, byte, byte) {
	multHi := func(v int, coeff int) int { return (v * coeff) >> 8 }
	clip8 := func(val int) byte {
		const yuvMask2 = (256 << 6) - 1
		if val&^yuvMask2 == 0 {
			return byte(val >> 6)
		}
		if val < 0 {
			return 0
		}
		return 255
	}
	yi, ui, vi := int(y), int(u), int(v)
	r := clip8(multHi(yi, 19077) + multHi(vi, 26149) - 14234)
	g := clip8(multHi(yi, 19077) - multHi(ui, 6419) - multHi(vi, 13320) + 8708)
	b := clip8(multHi(yi, 19077) + multHi(ui, 33050) - 17685)
	return r, g, b
}
