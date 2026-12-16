// This file ports Helpers::dompdf_getimagesize on top of the format sniffing
// of PHP's getimagesize (ext/standard/image.c), including the byte-size
// estimate and the type-string switch quirk of dompdf_getimagesize.

package image

import (
	"encoding/binary"
	"strings"

	"github.com/onpaysb/dompdf-go/svg"
)

// ImageInfo is one dompdf_getimagesize result: the width, height, type string,
// getimagesize type constant, mime type, channels, bits and the estimated
// memory size in bytes (the eight elements of the PHP array).
type ImageInfo struct {
	Width, Height float64
	Type          string
	TypeConst     int
	Mime          string
	Channels      int
	Bits          int
	Bytes         float64
}

// getimagesize type constants (PHP's IMAGETYPE_*).
const (
	ImageTypeGIF  = 1
	ImageTypeJPEG = 2
	ImageTypePNG  = 3
	ImageTypeBMP  = 6
	ImageTypeWEBP = 18
)

// ImageSize is Helpers::dompdf_getimagesize on the file's bytes: the intrinsic
// size and type of the image, or zero size and no type when neither
// getimagesize nor the BMP/SVG fallbacks recognise it. data may be nil, in
// which case fetch must return the file's content.
func ImageSize(data []byte) ImageInfo {
	var out ImageInfo
	var width, height *float64
	var typeConst *int
	var mime *string
	var channels, bits *int

	w, h, tc, m, ch, b, ok := phpGetImageSize(data)
	if ok {
		width, height, typeConst, mime, channels, bits = &w, &h, &tc, &m, &ch, &b
		if t, known := imageSizeTypes[tc]; known {
			out.Type = t
		}
	}

	if width == nil || height == nil {
		// The BMP and SVG sniffing of dompdf_getimagesize
		if len(data) >= 2 && string(data[:2]) == "BM" {
			meta := bmpMeta(data)
			w := float64(uint32(meta["width"]))
			h := float64(uint32(meta["height"]))
			width, height = &w, &h
			bt := "bmp"
			out.Type = bt
			tcv := ImageTypeBMP
			typeConst = &tcv
			mm := "image/bmp"
			mime = &mm
			bitsV := int(uint32(meta["bits"]))
			bits = &bitsV
			channelsV := 3
			if bitsV > 24 {
				channelsV = 4
			}
			channels = &channelsV
		} else if strings.Contains(string(data), "<svg") {
			w, h := svg.Dimensions(data)
			width, height = &w, &h
			out.Type = "svg"
			mm := "image/svg+xml"
			mime = &mm
			bitsV := 32
			bits = &bitsV
			channelsV := 4
			channels = &channelsV
		}
	}

	if width != nil && height != nil {
		// dompdf_getimagesize's switch: the case labels are the IMAGETYPE_*
		// integers but $type is a string such as "png", so no case ever
		// matches and the default branch runs
		c, b2 := 0, 0
		if channels != nil {
			c = *channels
		}
		if bits != nil {
			b2 = *bits
		}
		if c <= 0 {
			c = 3
		}
		if b2 <= 0 {
			b2 = 8
		}
		channels, bits = &c, &b2
		out.Bytes = *width * *height * float64(c) * (float64(b2) / 8)
	}

	if width != nil {
		out.Width = *width
	}
	if height != nil {
		out.Height = *height
	}
	if typeConst != nil {
		out.TypeConst = *typeConst
	}
	if mime != nil {
		out.Mime = *mime
	}
	if channels != nil {
		out.Channels = *channels
	} else {
		out.Channels = 4
	}
	if bits != nil {
		out.Bits = *bits
	} else {
		out.Bits = 8
	}
	return out
}

// imageSizeTypes is the $types map of dompdf_getimagesize.
var imageSizeTypes = map[int]string{
	ImageTypeJPEG: "jpeg",
	ImageTypeGIF:  "gif",
	ImageTypeBMP:  "bmp",
	ImageTypePNG:  "png",
	ImageTypeWEBP: "webp",
}

// phpGetImageSize is PHP's getimagesize on the file's bytes: width, height,
// type constant, mime type, channels and bits, where the handlers set them.
func phpGetImageSize(data []byte) (w, h float64, typeConst int, mime string, channels, bits int, ok bool) {
	switch {
	case len(data) >= 24 && string(data[:8]) == "\x89PNG\r\n\x1a\n" && string(data[12:16]) == "IHDR":
		w = float64(binary.BigEndian.Uint32(data[16:20]))
		h = float64(binary.BigEndian.Uint32(data[20:24]))
		bits = int(data[24])
		return w, h, ImageTypePNG, "image/png", 0, bits, true

	case len(data) >= 4 && data[0] == 0xFF && data[1] == 0xD8:
		if w, h, ok := jpegDimensions(data); ok {
			return w, h, ImageTypeJPEG, "image/jpeg", 3, 8, true
		}
		return 0, 0, 0, "", 0, 8, false

	case len(data) >= 10 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"):
		w = float64(binary.LittleEndian.Uint16(data[6:8]))
		h = float64(binary.LittleEndian.Uint16(data[8:10]))
		return w, h, ImageTypeGIF, "image/gif", 3, 8, true

	case len(data) >= 26 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		if w, h, ok := webpDimensions(data); ok {
			return w, h, ImageTypeWEBP, "image/webp", 0, 8, true
		}
		return 0, 0, 0, "", 0, 8, false

	case len(data) >= 26 && string(data[:2]) == "BM":
		meta := bmpMeta(data)
		w = float64(uint32(meta["width"]))
		h = float64(uint32(meta["height"]))
		bits = int(uint32(meta["bits"]))
		return w, h, ImageTypeBMP, "image/bmp", 0, bits, true
	}
	return 0, 0, 0, "", 0, 8, false
}

// bmpMeta is dompdf_getimagesize's
// unpack("vtype/Vfilesize/Vreserved/Voffset/Vheadersize/Vwidth/Vheight/vplanes/vbits/Vcompression/Vimagesize/Vxres/Vyres/Vcolors", ...)
// over the BMP headers (width and height kept unsigned, as unpack's V does).
func bmpMeta(data []byte) map[string]uint32 {
	m := map[string]uint32{}
	if len(data) < 38 {
		return m
	}
	m["width"] = binary.LittleEndian.Uint32(data[18:22])
	m["height"] = binary.LittleEndian.Uint32(data[22:26])
	m["bits"] = uint32(binary.LittleEndian.Uint16(data[28:30]))
	return m
}

// jpegDimensions scans the SOF markers for the image size (getimagesize).
func jpegDimensions(data []byte) (w, h float64, ok bool) {
	i := 2
	for i+4 <= len(data) {
		if data[i] != 0xFF {
			i++
			continue
		}
		marker := data[i+1]
		if marker == 0xD8 || marker == 0x01 || (marker >= 0xD0 && marker <= 0xD7) {
			i += 2
			continue
		}
		if i+4 > len(data) {
			break
		}
		segLen := int(binary.BigEndian.Uint16(data[i+2 : i+4]))
		// SOF0..SOF15 except DHT(C4), JPG(C8) and DAC(CC)
		if marker >= 0xC0 && marker <= 0xCF && marker != 0xC4 && marker != 0xC8 && marker != 0xCC {
			if i+9 <= len(data) {
				h = float64(binary.BigEndian.Uint16(data[i+5 : i+7]))
				w = float64(binary.BigEndian.Uint16(data[i+7 : i+9]))
				return w, h, true
			}
			break
		}
		if segLen < 2 {
			break
		}
		i += 2 + segLen
	}
	return 0, 0, false
}

// webpDimensions reads the VP8/VP8L/VP8X chunk dimensions (getimagesize).
func webpDimensions(data []byte) (w, h float64, ok bool) {
	chunk := string(data[12:16])
	switch chunk {
	case "VP8X":
		if len(data) >= 30 {
			w := uint32(data[24]) | uint32(data[25])<<8 | uint32(data[26])<<16
			h := uint32(data[27]) | uint32(data[28])<<8 | uint32(data[29])<<16
			return float64(w + 1), float64(h + 1), true
		}
	case "VP8 ":
		if len(data) >= 30 && data[23] == 0x9D && data[24] == 0x01 && data[25] == 0x2A {
			w := float64(binary.LittleEndian.Uint16(data[26:28]) & 0x3FFF)
			h := float64(binary.LittleEndian.Uint16(data[28:30]) & 0x3FFF)
			return w, h, true
		}
	case "VP8L":
		if len(data) >= 25 && data[20] == 0x2F {
			b := binary.LittleEndian.Uint32(data[21:25])
			w := float64(b&0x3FFF) + 1
			h := float64((b>>14)&0x3FFF) + 1
			return w, h, true
		}
	}
	return 0, 0, false
}
