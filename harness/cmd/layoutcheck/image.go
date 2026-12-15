// The image resolver of layoutcheck: the Image/Cache::resolve_url and
// Helpers::dompdf_getimagesize behaviour the image decorator needs at
// construction and reflow (local files, data URIs and remote URLs, with the
// broken-image fallback). The real port lands in the image package (M14);
// this resolves the same sizes for layout measurement.

package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/onpaysb/dompdf-go/css"
	"github.com/onpaysb/dompdf-go/frame"
	"github.com/onpaysb/dompdf-go/svg"
)

// brokenImage is Cache::$broken_image: the bundled placeholder SVG.
func brokenImage() string {
	return filepath.Join(rootDir, "lib", "res", "broken_image.svg")
}

// resolved memoises resolve_url results per URL (Cache::$_cache and
// dompdf_getimagesize's static cache).
var resolved = map[string]frame.ImageInfo{}

// imageResolver returns the Tree.ResolveImage hook for a document.
func imageResolver(protocol, host, basePath string) func(url string) frame.ImageInfo {
	return func(url string) frame.ImageInfo {
		if info, ok := resolved[url]; ok {
			return info
		}
		info := resolveImage(url, protocol, host, basePath)
		resolved[url] = info
		return info
	}
}

// resolveImage is Image/Cache::resolve_url plus the dompdf_getimagesize size.
func resolveImage(url, protocol, host, basePath string) frame.ImageInfo {
	full := css.BuildURL(protocol, host, basePath, url, []string{chroot})
	if full == nil {
		return brokenInfo("Unable to parse image URL")
	}

	data := readImageURL(*full)
	if len(data) == 0 {
		return brokenInfo("Image not found")
	}

	width, height, typ, ok := dompdfImageSize(data)
	_ = typ
	if !ok || width <= 0 || height <= 0 {
		return brokenInfo("Image type unknown")
	}

	return frame.ImageInfo{URL: *full, Width: width, Height: height}
}

// brokenInfo is the ImageException path of Cache::resolve_url: the frame
// resolves to the bundled broken image with its intrinsic size.
func brokenInfo(msg string) frame.ImageInfo {
	width, height, _, _ := dompdfImageSize(readBrokenImage())
	return frame.ImageInfo{URL: brokenImage(), Width: width, Height: height, Broken: true}
}

func readBrokenImage() []byte {
	data, _ := os.ReadFile(brokenImage())
	return data
}

// dompdfImageSize is Helpers::dompdf_getimagesize: the width and height of
// the image data and whether the type is one dompdf accepts.
func dompdfImageSize(data []byte) (width, height float64, typ string, ok bool) {
	switch {
	case len(data) >= 24 && bytes.Equal(data[:8], []byte("\x89PNG\r\n\x1a\n")) && string(data[12:16]) == "IHDR":
		w := binary.BigEndian.Uint32(data[16:20])
		h := binary.BigEndian.Uint32(data[20:24])
		return float64(w), float64(h), "png", true

	case len(data) >= 4 && data[0] == 0xFF && data[1] == 0xD8:
		if w, h, ok := jpegSize(data); ok {
			return w, h, "jpeg", true
		}
		return 0, 0, "jpeg", false

	case len(data) >= 10 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"):
		w := float64(binary.LittleEndian.Uint16(data[6:8]))
		h := float64(binary.LittleEndian.Uint16(data[8:10]))
		return w, h, "gif", true

	case len(data) >= 26 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		if w, h, ok := webpSize(data); ok {
			return w, h, "webp", true
		}
		return 0, 0, "webp", false

	case len(data) >= 26 && string(data[:2]) == "BM":
		// Helpers::dompdf_getimagesize's unpack("vtype/.../Vwidth/Vheight/...")
		w := float64(int32(binary.LittleEndian.Uint32(data[18:22])))
		h := float64(int32(binary.LittleEndian.Uint32(data[22:26])))
		return w, h, "bmp", true

	case bytes.Contains(data, []byte("<svg")):
		w, h := svg.Dimensions(data)
		return w, h, "svg", true
	}
	return 0, 0, "", false
}

// jpegSize scans the SOF segments (PHP's getimagesize).
func jpegSize(data []byte) (float64, float64, bool) {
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
				h := float64(binary.BigEndian.Uint16(data[i+5 : i+7]))
				w := float64(binary.BigEndian.Uint16(data[i+7 : i+9]))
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

// webpSize reads the VP8/VP8L/VP8X chunk dimensions (PHP's getimagesize).
func webpSize(data []byte) (float64, float64, bool) {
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

// decodeDataURI decodes a data: URI (Helpers::parse_data_uri's bytes).
func decodeDataURI(uri string) ([]byte, bool) {
	comma := strings.IndexByte(uri, ',')
	if comma < 0 {
		return nil, false
	}
	meta := uri[len("data:"):comma]
	payload := uri[comma+1:]
	if strings.HasSuffix(strings.ToLower(meta), ";base64") {
		data, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(strings.ReplaceAll(payload, "\n", ""), "\r", ""))
		if err != nil {
			// PHP's base64 decode is lenient
			data, _ = base64.StdEncoding.DecodeString(strings.TrimRight(strings.ReplaceAll(strings.ReplaceAll(payload, "\n", ""), "\r", ""), "="))
		}
		return data, err == nil || len(data) > 0
	}
	return []byte(queryUnescape(payload)), true
}

func queryUnescape(s string) string {
	out := make([]byte, 0, len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '%' && i+2 < len(s) {
			if b, ok := hexVal(s[i+1], s[i+2]); ok {
				out = append(out, b)
				i += 2
				continue
			}
		}
		if s[i] == '+' {
			out = append(out, ' ')
			continue
		}
		out = append(out, s[i])
	}
	return string(out)
}

func hexVal(a, b byte) (byte, bool) {
	hi, ok1 := hexDigit(a)
	lo, ok2 := hexDigit(b)
	if !ok1 || !ok2 {
		return 0, false
	}
	return hi<<4 | lo, true
}

func hexDigit(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}

func isAlpha(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// readImageURL reads a resolved image URL: a file:// path, a data URI or a
// remote URL (nil when it can't be read).
func readImageURL(full string) []byte {
	var data []byte
	var err error
	switch {
	case strings.HasPrefix(strings.ToLower(full), "data:"):
		data, _ = decodeDataURI(full)
	case strings.HasPrefix(strings.ToLower(full), "file://"):
		path := (full)[7:]
		if len(path) >= 3 && path[0] == '/' && isAlpha(path[1]) && path[2] == ':' {
			path = path[1:]
		}
		data, err = os.ReadFile(filepath.FromSlash(path))
	default:
		resp, httpErr := http.Get(full)
		if httpErr == nil {
			defer resp.Body.Close()
			buf := new(bytes.Buffer)
			buf.ReadFrom(resp.Body)
			data = buf.Bytes()
		}
		err = httpErr
	}
	if err != nil {
		return nil
	}
	return data
}
