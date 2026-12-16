package pdf

// GDDump decodes an image the way imagecreatefrom* does and returns the raw
// GD state as canonical JSON (the same dump as reference/gd.php's decode
// mode), for the imagecheck harness.

import (
	"crypto/sha1"
	"encoding/hex"
	"strconv"
	"strings"
)

// GDDump returns the JSON dump of the decoded image, or {"error":...}.
func GDDump(data []byte, typ string) []byte {
	var im *gdImage
	switch typ {
	case "jpeg":
		im = gdCreateFromJPEG(data)
	case "png":
		im = gdCreateFromPNG(data)
	case "gif":
		im = gdCreateFromGIF(data)
	case "bmp":
		im = gdCreateFromBMP(data)
	case "webp":
		im = gdCreateFromWebP(data)
	}
	if im == nil {
		return []byte(`{"error":"decode failed"}`)
	}
	return im.dump()
}

// alpha8 is GD's 7-bit alpha to the 8-bit PNG alpha (gdImagePngCtxEx).
func alpha8(a int) int { return 255 - ((a << 1) + (a >> 6)) }

func (im *gdImage) dump() []byte {
	var b strings.Builder
	b.WriteString(`{"w":`)
	b.WriteString(strconv.Itoa(im.w))
	b.WriteString(`,"h":`)
	b.WriteString(strconv.Itoa(im.h))
	b.WriteString(`,"truecolor":`)
	if im.trueColor {
		b.WriteString("true")
	} else {
		b.WriteString("false")
	}
	b.WriteString(`,"transparent":`)
	b.WriteString(strconv.Itoa(im.transparent))
	b.WriteString(`,"colorsTotal":`)
	b.WriteString(strconv.Itoa(im.colorsTotal))

	hash := sha1.New()
	if !im.trueColor {
		b.WriteString(`,"palette":"`)
		var pal strings.Builder
		for i := 0; i < im.colorsTotal; i++ {
			pal.WriteString(pad2(im.red[i]) + pad2(im.green[i]) + pad2(im.blue[i]) + pad2(im.alpha[i]))
		}
		b.WriteString(pal.String())
		b.WriteString(`"`)
		for _, idx := range im.pixels {
			hash.Write([]byte{idx})
		}
		if im.w*im.h <= 1<<19 {
			b.WriteString(`,"pixels":"`)
			for _, idx := range im.pixels {
				b.WriteString(pad2(int(idx)))
			}
			b.WriteString(`"`)
		}
	} else {
		buf := make([]byte, 4)
		for i, c := range im.tpixels {
			_ = i
			buf[0] = byte(gdGetRed(c))
			buf[1] = byte(gdGetGreen(c))
			buf[2] = byte(gdGetBlue(c))
			buf[3] = byte(alpha8(gdGetAlpha(c)))
			hash.Write(buf)
		}
		if im.w*im.h <= 1<<19 {
			b.WriteString(`,"pixels":"`)
			var pix strings.Builder
			for _, c := range im.tpixels {
				pix.WriteString(pad2(gdGetRed(c)) + pad2(gdGetGreen(c)) + pad2(gdGetBlue(c)) + pad2(alpha8(gdGetAlpha(c))))
			}
			b.WriteString(pix.String())
			b.WriteString(`"`)
		}
	}
	b.WriteString(`,"pixsha1":"`)
	b.WriteString(hex.EncodeToString(hash.Sum(nil)))
	b.WriteString(`"}`)
	return []byte(b.String())
}

func pad2(v int) string {
	const digits = "0123456789abcdef"
	return string([]byte{digits[(v>>4)&0xf], digits[v&0xf]})
}
