package pdf

// The output stages of libjpeg's decompression pipeline, ported so decoded
// JPEG pixels match imagecreatefromjpeg(): jidctint.c's integer IDCT
// (DCT_ISLOW), jdsample.c's upsamplers (fancy triangle filter included) and
// jdcolor.c's YCbCr to RGB conversion, with libjpeg's range limiting.

// jpegRangeLimit is libjpeg's post-IDCT range_limit table (jdmaster.c's
// prepare_range_limit_table): index with x & 1023, for an IDCT output
// centered at 0 (values -128..127 map to 0..255).
var jpegRangeLimit = func() [1024]byte {
	var t [1024]byte
	for i := 0; i < 128; i++ {
		t[i] = byte(i + 128)
	}
	for i := 128; i < 512; i++ {
		t[i] = 255
	}
	for i := 512; i < 896; i++ {
		t[i] = 0
	}
	for i := 896; i < 1024; i++ {
		t[i] = byte(i - 896)
	}
	return t
}()

// jpegIDCT islow constants (jidctint.c, BITS_IN_JSAMPLE == 8).
const (
	jpegConstBits = 13
	jpegPass1Bits = 2
)

const (
	jpegFix0298631336 = 2446
	jpegFix0390180644 = 3196
	jpegFix0541196100 = 4433
	jpegFix0765366865 = 6270
	jpegFix0899976223 = 7373
	jpegFix1175875602 = 9633
	jpegFix1501321110 = 12299
	jpegFix1847759065 = 15137
	jpegFix1961570560 = 16069
	jpegFix2053119869 = 16819
	jpegFix2562915447 = 20995
	jpegFix3072711026 = 25172
)

func jpegDescale(x int32, n int) int32 { return (x + (int32(1) << (n - 1))) >> n }

// jpegIDCTIslow is _jpeg_idct_islow: dequantization and the integer inverse
// DCT of one 8x8 block. in holds the dequantized coefficients in natural
// order (as reconstructBlock leaves them), out receives the 8x8 samples.
func jpegIDCTIslow(in *block, out *[64]byte) {
	var tmp0, tmp1, tmp2, tmp3 int32
	var tmp10, tmp11, tmp12, tmp13 int32
	var z1, z2, z3, z4, z5 int32
	var workspace [64]int32
	rl := &jpegRangeLimit

	// Pass 1: process columns from input, store into work array.
	for ctr := 0; ctr < 8; ctr++ {
		if in[8*1+ctr] == 0 && in[8*2+ctr] == 0 && in[8*3+ctr] == 0 &&
			in[8*4+ctr] == 0 && in[8*5+ctr] == 0 && in[8*6+ctr] == 0 &&
			in[8*7+ctr] == 0 {
			dcval := in[8*0+ctr] << jpegPass1Bits
			for i := 0; i < 8; i++ {
				workspace[8*i+ctr] = dcval
			}
			continue
		}

		// Even part
		z2 = in[8*2+ctr]
		z3 = in[8*6+ctr]

		z1 = (z2 + z3) * jpegFix0541196100
		tmp2 = z1 + z3*(-jpegFix1847759065)
		tmp3 = z1 + z2*jpegFix0765366865

		z2 = in[8*0+ctr]
		z3 = in[8*4+ctr]

		tmp0 = (z2 + z3) << jpegConstBits
		tmp1 = (z2 - z3) << jpegConstBits

		tmp10 = tmp0 + tmp3
		tmp13 = tmp0 - tmp3
		tmp11 = tmp1 + tmp2
		tmp12 = tmp1 - tmp2

		// Odd part
		tmp0 = in[8*7+ctr]
		tmp1 = in[8*5+ctr]
		tmp2 = in[8*3+ctr]
		tmp3 = in[8*1+ctr]

		z1 = tmp0 + tmp3
		z2 = tmp1 + tmp2
		z3 = tmp0 + tmp2
		z4 = tmp1 + tmp3
		z5 = (z3 + z4) * jpegFix1175875602

		tmp0 = tmp0 * jpegFix0298631336
		tmp1 = tmp1 * jpegFix2053119869
		tmp2 = tmp2 * jpegFix3072711026
		tmp3 = tmp3 * jpegFix1501321110
		z1 = z1 * -jpegFix0899976223
		z2 = z2 * -jpegFix2562915447
		z3 = z3 * -jpegFix1961570560
		z4 = z4 * -jpegFix0390180644

		z3 += z5
		z4 += z5

		tmp0 += z1 + z3
		tmp1 += z2 + z4
		tmp2 += z2 + z3
		tmp3 += z1 + z4

		workspace[8*0+ctr] = jpegDescale(tmp10+tmp3, jpegConstBits-jpegPass1Bits)
		workspace[8*7+ctr] = jpegDescale(tmp10-tmp3, jpegConstBits-jpegPass1Bits)
		workspace[8*1+ctr] = jpegDescale(tmp11+tmp2, jpegConstBits-jpegPass1Bits)
		workspace[8*6+ctr] = jpegDescale(tmp11-tmp2, jpegConstBits-jpegPass1Bits)
		workspace[8*2+ctr] = jpegDescale(tmp12+tmp1, jpegConstBits-jpegPass1Bits)
		workspace[8*5+ctr] = jpegDescale(tmp12-tmp1, jpegConstBits-jpegPass1Bits)
		workspace[8*3+ctr] = jpegDescale(tmp13+tmp0, jpegConstBits-jpegPass1Bits)
		workspace[8*4+ctr] = jpegDescale(tmp13-tmp0, jpegConstBits-jpegPass1Bits)
	}

	// Pass 2: process rows from work array, store into output array.
	for ctr := 0; ctr < 8; ctr++ {
		wsptr := workspace[8*ctr : 8*ctr+8]

		if wsptr[1] == 0 && wsptr[2] == 0 && wsptr[3] == 0 && wsptr[4] == 0 &&
			wsptr[5] == 0 && wsptr[6] == 0 && wsptr[7] == 0 {
			dcval := rl[(jpegDescale(wsptr[0], jpegPass1Bits+3))&1023]
			for i := 0; i < 8; i++ {
				out[8*ctr+i] = dcval
			}
			continue
		}

		// Even part
		z2 = wsptr[2]
		z3 = wsptr[6]

		z1 = (z2 + z3) * jpegFix0541196100
		tmp2 = z1 + z3*(-jpegFix1847759065)
		tmp3 = z1 + z2*jpegFix0765366865

		tmp0 = (wsptr[0] + wsptr[4]) << jpegConstBits
		tmp1 = (wsptr[0] - wsptr[4]) << jpegConstBits

		tmp10 = tmp0 + tmp3
		tmp13 = tmp0 - tmp3
		tmp11 = tmp1 + tmp2
		tmp12 = tmp1 - tmp2

		// Odd part
		tmp0 = wsptr[7]
		tmp1 = wsptr[5]
		tmp2 = wsptr[3]
		tmp3 = wsptr[1]

		z1 = tmp0 + tmp3
		z2 = tmp1 + tmp2
		z3 = tmp0 + tmp2
		z4 = tmp1 + tmp3
		z5 = (z3 + z4) * jpegFix1175875602

		tmp0 = tmp0 * jpegFix0298631336
		tmp1 = tmp1 * jpegFix2053119869
		tmp2 = tmp2 * jpegFix3072711026
		tmp3 = tmp3 * jpegFix1501321110
		z1 = z1 * -jpegFix0899976223
		z2 = z2 * -jpegFix2562915447
		z3 = z3 * -jpegFix1961570560
		z4 = z4 * -jpegFix0390180644

		z3 += z5
		z4 += z5

		tmp0 += z1 + z3
		tmp1 += z2 + z4
		tmp2 += z2 + z3
		tmp3 += z1 + z4

		out[8*ctr+0] = rl[(jpegDescale(tmp10+tmp3, jpegConstBits+jpegPass1Bits+3))&1023]
		out[8*ctr+7] = rl[(jpegDescale(tmp10-tmp3, jpegConstBits+jpegPass1Bits+3))&1023]
		out[8*ctr+1] = rl[(jpegDescale(tmp11+tmp2, jpegConstBits+jpegPass1Bits+3))&1023]
		out[8*ctr+6] = rl[(jpegDescale(tmp11-tmp2, jpegConstBits+jpegPass1Bits+3))&1023]
		out[8*ctr+2] = rl[(jpegDescale(tmp12+tmp1, jpegConstBits+jpegPass1Bits+3))&1023]
		out[8*ctr+5] = rl[(jpegDescale(tmp12-tmp1, jpegConstBits+jpegPass1Bits+3))&1023]
		out[8*ctr+3] = rl[(jpegDescale(tmp13+tmp0, jpegConstBits+jpegPass1Bits+3))&1023]
		out[8*ctr+4] = rl[(jpegDescale(tmp13-tmp0, jpegConstBits+jpegPass1Bits+3))&1023]
	}
}

// jpegYCCRGBTables are jdcolor.c's build_ycc_rgb_table results (SCALEBITS 16).
var (
	jpegCr_r_tab, jpegCb_b_tab [256]int32
	jpegCr_g_tab, jpegCb_g_tab [256]int32
)

func init() {
	const fix140200 = 91881  // FIX(1.40200)
	const fix177200 = 116130 // FIX(1.77200)
	const fix071414 = 46802  // FIX(0.71414)
	const fix034414 = 22554  // FIX(0.34414)
	const oneHalf = 1 << 15
	for i, x := 0, int32(-128); i <= 255; i, x = i+1, x+1 {
		jpegCr_r_tab[i] = (fix140200*x + oneHalf) >> 16
		jpegCb_b_tab[i] = (fix177200*x + oneHalf) >> 16
		jpegCr_g_tab[i] = -fix071414 * x
		jpegCb_g_tab[i] = -fix034414*x + oneHalf
	}
}

// jpegPlane is one component's samples at its own resolution (the block grid
// padded to whole 8x8 blocks), as libjpeg keeps them between the IDCT and the
// upsampler.
type jpegPlane struct {
	w, h int
	pix  []byte
}

// jpegOutput runs libjpeg's upsampling and color conversion over the decoded
// component planes and returns the truecolor GD image.
func (d *decoder) jpegOutput() *gdImage {
	width, height := d.width, d.height
	im := gdCreateTrueColor(width, height)
	if im == nil {
		return nil
	}

	// grayscale_convert: the samples copied (GD replicates them to RGB)
	if d.nComp == 1 {
		y := d.jpegUpsample(0)
		for row := 0; row < height; row++ {
			for col := 0; col < width; col++ {
				v := y.pix[row*width+col]
				im.tpixels[row*width+col] = gdTrueColorAlpha(int(v), int(v), int(v), 0)
			}
		}
		return im
	}
	if d.nComp != 3 {
		return nil // 4-component (CMYK) JPEGs are not decoded as GD does
	}

	// ycc_rgb_convert, or null_convert for RGB JPEGs (Adobe APP14 "Unknown")
	rgbJPEG := d.adobeTransformValid && d.adobeTransform == adobeTransformUnknown

	planes := [3]*jpegPlane{}
	for i := 0; i < 3; i++ {
		planes[i] = d.jpegUpsample(i)
		if planes[i] == nil {
			return nil
		}
	}
	crr, cbb, crg, cbg := &jpegCr_r_tab, &jpegCb_b_tab, &jpegCr_g_tab, &jpegCb_g_tab
	for row := 0; row < height; row++ {
		for col := 0; col < width; col++ {
			i := row*width + col
			var r, g, b byte
			if rgbJPEG {
				r = planes[0].pix[i]
				g = planes[1].pix[i]
				b = planes[2].pix[i]
			} else {
				y := int(planes[0].pix[i])
				cb := int(planes[1].pix[i])
				cr := int(planes[2].pix[i])
				r = jpegClamp8(y + int(crr[cr]))
				g = jpegClamp8(y + int((cbg[cb]+crg[cr])>>16))
				b = jpegClamp8(y + int(cbb[cb]))
			}
			im.tpixels[i] = gdTrueColorAlpha(int(r), int(g), int(b), 0)
		}
	}
	return im
}

// jpegClamp8 is the simple range_limit table of color conversion.
func jpegClamp8(v int) byte {
	if v < 0 {
		return 0
	}
	if v > 255 {
		return 255
	}
	return byte(v)
}

// jpegUpsample is jdsample.c's _jinit_upsampler selection over one component:
// the samples are expanded to the output size with the method libjpeg picks
// (fullsize, the fancy triangle filters or the box filters). It returns a
// width x height plane, or nil for fractional sampling ratios.
func (d *decoder) jpegUpsample(ci int) *jpegPlane {
	width, height := d.width, d.height
	comp := &d.comp[ci]
	p := d.planes[ci]
	downW := (width*comp.h + d.maxH - 1) / d.maxH
	downH := (height*comp.v + d.maxV - 1) / d.maxV

	hIn, vIn := comp.h, comp.v
	hOut, vOut := d.maxH, d.maxV
	const doFancy = true // cinfo->do_fancy_upsampling (min_DCT_scaled_size is 8)

	switch {
	case hIn == hOut && vIn == vOut:
		// fullsize_upsample: the input rows as they are
		out := &jpegPlane{w: width, h: height, pix: make([]byte, width*height)}
		for row := 0; row < height; row++ {
			copy(out.pix[row*width:(row+1)*width], p.pix[row*p.w:row*p.w+width])
		}
		return out

	case hIn*2 == hOut && vIn == vOut:
		// h2v1: one output row per input row
		out := &jpegPlane{w: width, h: height, pix: make([]byte, width*height)}
		for row := 0; row < height; row++ {
			in := p.pix[row*p.w : row*p.w+downW]
			dst := out.pix[row*width : (row+1)*width]
			if doFancy && downW > 2 {
				jpegH2v1Fancy(in, dst)
			} else {
				jpegH2v1Box(in, dst)
			}
		}
		return out

	case hIn == hOut && vIn*2 == vOut && doFancy:
		// h1v2_fancy: two output rows per input row
		out := &jpegPlane{w: width, h: height, pix: make([]byte, width*height)}
		for row := 0; row < height; row++ {
			sr := row / 2
			if row%2 == 0 {
				jpegH1v2Fancy(p, sr, sr-1, downH, 1, out.pix[row*width:(row+1)*width])
			} else {
				jpegH1v2Fancy(p, sr, sr+1, downH, 2, out.pix[row*width:(row+1)*width])
			}
		}
		return out

	case hIn*2 == hOut && vIn*2 == vOut:
		// h2v2: two output rows per input row
		out := &jpegPlane{w: width, h: height, pix: make([]byte, width*height)}
		for row := 0; row < height; row++ {
			sr := row / 2
			dst := out.pix[row*width : (row+1)*width]
			if doFancy && downW > 2 {
				if row%2 == 0 {
					jpegH2v2Fancy(p, sr, sr-1, downW, downH, dst)
				} else {
					jpegH2v2Fancy(p, sr, sr+1, downW, downH, dst)
				}
			} else {
				in := p.pix[sr*p.w : sr*p.w+downW]
				jpegH2v1Box(in, dst)
			}
		}
		return out

	case hOut%hIn == 0 && vOut%vIn == 0:
		// int_upsample: box replication of each sample
		out := &jpegPlane{w: width, h: height, pix: make([]byte, width*height)}
		he, ve := hOut/hIn, vOut/vIn
		for row := 0; row < height; row++ {
			sr := row / ve
			if sr >= downH {
				sr = downH - 1
			}
			for col := 0; col < width; col++ {
				sc := col / he
				if sc >= downW {
					sc = downW - 1
				}
				out.pix[row*width+col] = p.pix[sr*p.w+sc]
			}
		}
		return out
	}
	return nil // JERR_FRACT_SAMPLE_NOTIMPL
}

// jpegH2v1Box is h2v1_upsample: sample replication.
func jpegH2v1Box(in, dst []byte) {
	for x := 0; x < len(dst); x++ {
		dst[x] = in[x/2]
	}
}

// jpegH2v1Fancy is h2v1_fancy_upsample: the horizontal triangle filter.
func jpegH2v1Fancy(in, dst []byte) {
	n := len(in)
	// Special case for first column
	setIf(dst, 0, in[0])
	setIf(dst, 1, byte((int(in[0])*3+int(in[1])+2)>>2))

	for k := 1; k <= n-2; k++ {
		invalue := int(in[k]) * 3
		setIf(dst, 2*k, byte((invalue+int(in[k-1])+1)>>2))
		setIf(dst, 2*k+1, byte((invalue+int(in[k+1])+2)>>2))
	}

	// Special case for last column
	setIf(dst, 2*(n-1), byte((int(in[n-1])*3+int(in[n-2])+1)>>2))
	setIf(dst, 2*(n-1)+1, in[n-1])
}

// jpegH1v2Fancy is h1v2_fancy_upsample for one output row: the vertical
// triangle filter between nearest (sr) and next nearest (nr) input rows.
func jpegH1v2Fancy(p *jpegPlane, sr, nr, downH, bias int, dst []byte) {
	if nr < 0 {
		nr = 0
	}
	if nr >= downH {
		nr = downH - 1
	}
	inptr0 := p.pix[sr*p.w : (sr+1)*p.w]
	inptr1 := p.pix[nr*p.w : (nr+1)*p.w]
	for x := 0; x < len(dst) && x < p.w; x++ {
		thiscolsum := int(inptr0[x])*3 + int(inptr1[x])
		dst[x] = byte((thiscolsum + bias) >> 2)
	}
}

// jpegH2v2Fancy is h2v2_fancy_upsample for one output row: the 2D triangle
// filter over the nearest (sr) and next nearest (nr) input rows.
func jpegH2v2Fancy(p *jpegPlane, sr, nr, n, downH int, dst []byte) {
	if nr < 0 {
		nr = 0
	}
	if nr >= downH {
		nr = downH - 1
	}
	inptr0 := p.pix[sr*p.w : (sr+1)*p.w]
	inptr1 := p.pix[nr*p.w : (nr+1)*p.w]

	colsum := func(k int) int { return int(inptr0[k])*3 + int(inptr1[k]) }

	// Special case for first column
	thiscolsum := colsum(0)
	nextcolsum := colsum(1)
	setIf(dst, 0, byte((thiscolsum*4+8)>>4))
	setIf(dst, 1, byte((thiscolsum*3+nextcolsum+7)>>4))
	lastcolsum := thiscolsum
	thiscolsum = nextcolsum

	for k := 1; k <= n-2; k++ {
		nextcolsum = colsum(k + 1)
		setIf(dst, 2*k, byte((thiscolsum*3+lastcolsum+8)>>4))
		setIf(dst, 2*k+1, byte((thiscolsum*3+nextcolsum+7)>>4))
		lastcolsum = thiscolsum
		thiscolsum = nextcolsum
	}

	// Special case for last column
	setIf(dst, 2*(n-1), byte((thiscolsum*3+lastcolsum+8)>>4))
	setIf(dst, 2*(n-1)+1, byte((thiscolsum*4+7)>>4))
}

// setIf writes a sample when the output column is inside the image (the
// upsamplers write past the last column, which the color conversion ignores).
func setIf(dst []byte, i int, v byte) {
	if i < len(dst) {
		dst[i] = v
	}
}

// block is a dequantized 8x8 DCT block in natural order (dct.go's type).
type block [64]int32

// blockSize is the number of coefficients in a block.
const blockSize = 64
