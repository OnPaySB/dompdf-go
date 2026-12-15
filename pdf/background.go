package pdf

// The GD part of AbstractRenderer::_background_image: the background is
// drawn into a truecolor GD image of the box's pixel size, with the (resized)
// image copied or tiled into it, then handed to Cpdf as a PNG.

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"math"
)

// BackgroundTile builds the background image. data is the image file of
// type typ; orgW/orgH its intrinsic size and imgW/imgH the resized size;
// bgW/bgH the background size, bgX/bgY the start offsets and repeat the
// resolved repeat mode. It returns the PNG imagepng() writes (with the alpha
// channel saved for PNG sources) and ok false where PHP returns without
// drawing.
func BackgroundTile(data []byte, typ string, orgW, orgH, imgW, imgH, bgW, bgH, bgX, bgY int, repeat string) ([]byte, bool) {
	bg := gdCreateTrueColor(bgW, bgH)

	var src *gdImage
	switch typ {
	case "png":
		bg.saveAlpha = true
		bg.alphaBlending = false
		src = gdCreateFromPNG(data)
	case "jpeg":
		src = gdCreateFromJPEG(data)
	case "gif":
		src = gdCreateFromGIF(data)
	default:
		// bmp and webp (Helpers::imagecreatefrombmp, imagecreatefromwebp) are M14
		return nil, false
	}
	if src == nil {
		return nil, false
	}

	if imgW != orgW || imgH != orgH {
		newSrc := gdCreateTrueColor(imgW, imgH)
		newSrc.alphaBlending = false
		newSrc.saveAlpha = true
		gdCopyResampled(newSrc, src, 0, 0, 0, 0, imgW, imgH, src.w, src.h)
		src = newSrc
	}

	// Set the transparent color (palette images only: imagecolorstotal is 0
	// for truecolor images)
	if ti := src.transparent; ti >= 0 && ti < src.colorsTotal {
		c := gdTrueColorAlpha(src.red[ti], src.green[ti], src.blue[ti], 0)
		bg.fill(0, 0, c)
		bg.transparent = int(c)
	}

	var dstX, srcX, dstY, srcY int
	if bgX < 0 {
		dstX, srcX = 0, -bgX
	} else {
		srcX, dstX = 0, bgX
	}
	if bgY < 0 {
		dstY, srcY = 0, -bgY
	} else {
		srcY, dstY = 0, bgY
	}

	startX, startY := bgX, bgY

	switch repeat {
	case "no-repeat":
		gdCopy(bg, src, dstX, dstY, srcX, srcY, imgW, imgH)
	case "repeat-x":
		for bgX = startX; bgX < bgW; bgX += imgW {
			var w int
			if bgX < 0 {
				dstX, srcX, w = 0, -bgX, imgW+bgX
			} else {
				dstX, srcX, w = bgX, 0, imgW
			}
			gdCopy(bg, src, dstX, dstY, srcX, srcY, w, imgH)
		}
	case "repeat-y":
		for bgY = startY; bgY < bgH; bgY += imgH {
			var h int
			if bgY < 0 {
				dstY, srcY, h = 0, -bgY, imgH+bgY
			} else {
				dstY, srcY, h = bgY, 0, imgH
			}
			gdCopy(bg, src, dstX, dstY, srcX, srcY, imgW, h)
		}
	case "repeat":
		for bgY = startY; bgY < bgH; bgY += imgH {
			for bgX = startX; bgX < bgW; bgX += imgW {
				var w, h int
				if bgX < 0 {
					dstX, srcX, w = 0, -bgX, imgW+bgX
				} else {
					dstX, srcX, w = bgX, 0, imgW
				}
				if bgY < 0 {
					dstY, srcY, h = 0, -bgY, imgH+bgY
				} else {
					dstY, srcY, h = bgY, 0, imgH
				}
				gdCopy(bg, src, dstX, dstY, srcX, srcY, w, h)
			}
		}
	}

	return bg.png(), true
}

// gdCreateTrueColor is imagecreatetruecolor(): opaque black, alpha blending
// on.
func gdCreateTrueColor(w, h int) *gdImage {
	return &gdImage{w: w, h: h, trueColor: true, tpixels: make([]int32, w*h), transparent: -1, alphaBlending: true}
}

// gdCreateFromJPEG is imagecreatefromjpeg() through Go's JPEG decoder.
func gdCreateFromJPEG(data []byte) *gdImage {
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	b := img.Bounds()
	im := gdCreateTrueColor(b.Dx(), b.Dy())
	for y := 0; y < im.h; y++ {
		for x := 0; x < im.w; x++ {
			c := color.NRGBAModel.Convert(img.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			im.tpixels[y*im.w+x] = gdTrueColorAlpha(int(c.R), int(c.G), int(c.B), 0)
		}
	}
	return im
}

// gdCreateFromGIF is imagecreatefromgif(): a palette image with the GIF's
// transparent index.
func gdCreateFromGIF(data []byte) *gdImage {
	img, err := gif.Decode(bytes.NewReader(data))
	if err != nil {
		return nil
	}
	p, ok := img.(*image.Paletted)
	if !ok {
		return nil
	}
	b := p.Bounds()
	im := &gdImage{w: b.Dx(), h: b.Dy(), transparent: -1, alphaBlending: true}
	im.pixels = make([]uint8, im.w*im.h)
	for y := 0; y < im.h; y++ {
		copy(im.pixels[y*im.w:(y+1)*im.w], p.Pix[y*p.Stride:y*p.Stride+im.w])
	}
	for i, c := range p.Palette {
		if i >= 256 {
			break
		}
		r, g, bb, a := c.RGBA()
		im.red[i], im.green[i], im.blue[i] = int(r>>8), int(g>>8), int(bb>>8)
		if a == 0 {
			im.transparent = i
		}
	}
	im.colorsTotal = len(p.Palette)
	return im
}

// truecolorPixel is gdImageGetTrueColorPixel (0 outside the image).
func (im *gdImage) truecolorPixel(x, y int) int32 {
	if x < 0 || y < 0 || x >= im.w || y >= im.h {
		return 0
	}
	i := y*im.w + x
	if im.trueColor {
		return im.tpixels[i]
	}
	p := int(im.pixels[i])
	a := im.alpha[p]
	if im.transparent == p {
		a = gdAlphaTransparent
	}
	return gdTrueColorAlpha(im.red[p], im.green[p], im.blue[p], a)
}

// setPixel is gdImageSetPixel on a truecolor image.
func (im *gdImage) setPixel(x, y int, c int32) {
	if x < 0 || y < 0 || x >= im.w || y >= im.h {
		return
	}
	i := y*im.w + x
	if im.alphaBlending {
		im.tpixels[i] = gdAlphaBlend(im.tpixels[i], c)
	} else {
		im.tpixels[i] = c
	}
}

// fill is imagefill() on a truecolor image whose pixels all have one color
// (a new image): every pixel becomes c.
func (im *gdImage) fill(x, y int, c int32) {
	old := im.tpixels[y*im.w+x]
	if old == c {
		return
	}
	for i, p := range im.tpixels {
		if p == old {
			im.setPixel(i%im.w, i/im.w, c)
		}
	}
}

// gdCopy is imagecopy() onto a truecolor image.
func gdCopy(dst, src *gdImage, dstX, dstY, srcX, srcY, w, h int) {
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if src.trueColor {
				c := src.truecolorPixel(srcX+x, srcY+y)
				if int(c) != src.transparent {
					dst.setPixel(dstX+x, dstY+y, c)
				}
				continue
			}
			sx, sy := srcX+x, srcY+y
			c := 0
			if sx >= 0 && sy >= 0 && sx < src.w && sy < src.h {
				c = int(src.pixels[sy*src.w+sx])
			}
			if c != src.transparent {
				dst.setPixel(dstX+x, dstY+y, gdTrueColorAlpha(src.red[c], src.green[c], src.blue[c], src.alpha[c]))
			}
		}
	}
}

func floorCast(v float64) float64 { return float64(int64(v)) }

// floorf is C's floorf() on a double argument (converted to float).
func floorf(v float64) float64 { return float64(float32(math.Floor(float64(float32(v))))) }

// gdCopyResampled is imagecopyresampled() onto a truecolor image (PHP's
// bundled libgd gdImageCopyResampled).
func gdCopyResampled(dst, src *gdImage, dstX, dstY, srcX, srcY, dstW, dstH, srcW, srcH int) {
	for y := dstY; y < dstY+dstH; y++ {
		sy1 := (float64(y) - float64(dstY)) * float64(srcH) / float64(dstH)
		sy2 := (float64(y+1) - float64(dstY)) * float64(srcH) / float64(dstH)
		for x := dstX; x < dstX+dstW; x++ {
			var spixels, red, green, blue, alpha, alphaSum, contribSum float64
			sx1 := (float64(x) - float64(dstX)) * float64(srcW) / float64(dstW)
			sx2 := (float64(x+1) - float64(dstX)) * float64(srcW) / float64(dstW)
			sy := sy1
			for {
				var yportion float64
				if floorCast(sy) == floorCast(sy1) {
					yportion = 1.0 - (sy - floorCast(sy))
					if yportion > sy2-sy1 {
						yportion = sy2 - sy1
					}
					sy = floorCast(sy)
				} else if sy == floorf(sy2) {
					yportion = sy2 - floorCast(sy2)
				} else {
					yportion = 1.0
				}
				sx := sx1
				for {
					var xportion float64
					if floorf(sx) == floorCast(sx1) {
						xportion = 1.0 - (sx - floorCast(sx))
						if xportion > sx2-sx1 {
							xportion = sx2 - sx1
						}
						sx = floorCast(sx)
					} else if sx == floorf(sx2) {
						xportion = sx2 - floorCast(sx2)
					} else {
						xportion = 1.0
					}
					pcontribution := xportion * yportion
					p := src.truecolorPixel(int(sx)+srcX, int(sy)+srcY)

					alphaFactor := float64(gdAlphaMax-gdGetAlpha(p)) * pcontribution
					red += float64(gdGetRed(p)) * alphaFactor
					green += float64(gdGetGreen(p)) * alphaFactor
					blue += float64(gdGetBlue(p)) * alphaFactor
					alpha += float64(gdGetAlpha(p)) * pcontribution
					alphaSum += alphaFactor
					contribSum += pcontribution
					spixels += xportion * yportion
					sx += 1.0
					if !(sx < sx2) {
						break
					}
				}
				sy += 1.0
				if !(sy < sy2) {
					break
				}
			}

			if spixels != 0 {
				red /= spixels
				green /= spixels
				blue /= spixels
				alpha /= spixels
			}
			if alphaSum != 0 {
				if contribSum != 0 {
					alphaSum /= contribSum
				}
				red /= alphaSum
				green /= alphaSum
				blue /= alphaSum
			}
			// Round up closest next channel value and clamp to max channel value
			red = roundChannel(red, 255.5, 255)
			blue = roundChannel(blue, 255.5, 255)
			green = roundChannel(green, 255.5, 255)
			alpha = roundChannel(alpha, gdAlphaMax+0.5, gdAlphaMax)
			dst.setPixel(x, y, gdTrueColorAlpha(int(red), int(green), int(blue), int(alpha)))
		}
	}
}

// roundChannel is `v >= limit ? max : v + 0.5`.
func roundChannel(v, limit, max float64) float64 {
	if v >= limit {
		return max
	}
	return v + 0.5
}

// png is imagepng() of a truecolor image: RGBA when the alpha channel is
// saved, else RGB with a tRNS chunk for the transparent color.
func (im *gdImage) png() []byte {
	if !im.saveAlpha {
		return truecolorPNG(im.w, im.h, im.tpixels, im.transparent)
	}
	rgba := make([]byte, im.w*im.h*4)
	for i, c := range im.tpixels {
		a := gdGetAlpha(c)
		rgba[i*4] = byte(c >> 16)
		rgba[i*4+1] = byte(c >> 8)
		rgba[i*4+2] = byte(c)
		rgba[i*4+3] = byte(255 - ((a << 1) + (a >> 6)))
	}
	return encodePNG(im.w, im.h, 6, rgba, nil)
}
