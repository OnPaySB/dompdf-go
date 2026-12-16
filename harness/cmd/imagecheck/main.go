// imagecheck compares the Go image decoders and the GIF/BMP/WebP conversions
// with PHP's GD (reference/gd.php), pixel for pixel and structure for
// structure. It is the parity evidence for the M14 decoder work.

package main

import (
	"bytes"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/onpaysb/dompdf-go/pdf"
)

type gdDump struct {
	W           int    `json:"w"`
	H           int    `json:"h"`
	Truecolor   bool   `json:"truecolor"`
	Transparent int    `json:"transparent"`
	ColorsTotal int    `json:"colorsTotal"`
	Palette     string `json:"palette"`
	Pixels      string `json:"pixels"`
	PixSHA1     string `json:"pixsha1"`
	Error       string `json:"error"`
	IHDR        string `json:"ihdr"`
	Chunks      string `json:"chunks"`
	PLTE        string `json:"plte"`
	TRNS        string `json:"trns"`
	Type        string `json:"type"`
}

var root string

func repoRoot() string { return root }

func main() {
	root, _ = os.Getwd()
	if _, err := os.Stat(filepath.Join(root, "fixtures")); err != nil {
		root, _ = filepath.Abs(filepath.Join("..", "..", ".."))
	}
	outDir := filepath.Join(root, "harness", "out", "imagetest")
	os.MkdirAll(outDir, 0o755)

	// Generated edge cases (deterministic GD encoders)
	genCases(outDir)

	files := map[string]string{}
	add := func(path string) {
		data, err := os.ReadFile(path)
		if err != nil {
			return
		}
		typ := sniffType(data)
		if typ == "" {
			return
		}
		files[path] = typ
	}
	for _, p := range []string{
		"fixtures/features/assets/photo.jpg",
		"fixtures/features/assets/photo-gray.jpg",
		"fixtures/features/assets/photo-progressive.jpg",
		"fixtures/features/assets/photo.bmp",
		"fixtures/features/assets/photo.gif",
		"fixtures/features/assets/photo.webp",
		"fixtures/dompdf/bad.bmp",
	} {
		add(filepath.Join(root, filepath.FromSlash(p)))
	}
	matches, _ := filepath.Glob(filepath.Join(root, "fixtures", "onpay", "images", "*"))
	for _, p := range matches {
		add(p)
	}
	generated, _ := filepath.Glob(filepath.Join(outDir, "*"))
	for _, p := range generated {
		if strings.HasSuffix(p, ".json") {
			continue
		}
		add(p)
	}

	ok, failed := 0, 0
	for path, typ := range files {
		name := strings.TrimPrefix(path, root+string(os.PathSeparator))
		if checkDecode(path, name, typ) && checkConvert(path, name, typ) {
			ok++
			fmt.Printf("ok   %s\n", name)
		} else {
			failed++
		}
	}
	fmt.Printf("\n%d OK, %d failed\n", ok, failed)
	if failed > 0 {
		os.Exit(1)
	}
}

// sniffType is the image type of a file's bytes (dompdf_getimagesize's).
func sniffType(data []byte) string {
	switch {
	case len(data) >= 24 && string(data[:8]) == "\x89PNG\r\n\x1a\n":
		return "png"
	case len(data) >= 4 && data[0] == 0xFF && data[1] == 0xD8:
		return "jpeg"
	case len(data) >= 10 && (string(data[:6]) == "GIF87a" || string(data[:6]) == "GIF89a"):
		return "gif"
	case len(data) >= 26 && string(data[:2]) == "BM":
		return "bmp"
	case len(data) >= 26 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		return "webp"
	}
	return ""
}

// phpDump runs reference/gd.php and decodes its JSON.
func phpDump(mode, file string) *gdDump {
	cmd := exec.Command("php", "reference/gd.php", mode, file)
	cmd.Dir = repoRoot()
	out, err := cmd.Output()
	if err != nil {
		fmt.Fprintf(os.Stderr, "php %s %s: %v\n", mode, file, err)
		return &gdDump{Error: "php failed"}
	}
	var d gdDump
	if err := json.Unmarshal(out, &d); err != nil {
		fmt.Fprintf(os.Stderr, "php %s %s: bad json: %s\n", mode, file, out)
		return &gdDump{Error: "bad json"}
	}
	return &d
}

// checkDecode compares the decoders' raw GD state: PHP's imagecreatefrom*
// against the Go decode.
func checkDecode(path, name, typ string) bool {
	php := phpDump("decode", path)
	data, _ := os.ReadFile(path)
	var goD gdDump
	if err := json.Unmarshal(pdf.GDDump(data, typ), &goD); err != nil {
		fmt.Printf("FAIL %s decode: %v\n", name, err)
		return false
	}
	if php.Error != "" || goD.Error != "" {
		if php.Error == goD.Error {
			return true
		}
		fmt.Printf("FAIL %s decode: php %q go %q\n", name, php.Error, goD.Error)
		return false
	}
	if php.W != goD.W || php.H != goD.H || php.Truecolor != goD.Truecolor ||
		php.Transparent != goD.Transparent || php.ColorsTotal != goD.ColorsTotal ||
		php.Palette != goD.Palette || php.PixSHA1 != goD.PixSHA1 {
		fmt.Printf("FAIL %s decode: %s\n", name, gdDiff(php, &goD))
		return false
	}
	return true
}

// checkConvert compares the _convert_to_png results: the PNG structure and
// the decoded pixels.
func checkConvert(path, name, typ string) bool {
	if typ == "jpeg" || typ == "png" {
		return true // passthrough, no conversion
	}
	php := phpDump("convert", path)
	data, _ := os.ReadFile(path)
	if php.Error != "" {
		fmt.Printf("FAIL %s convert: %s\n", name, php.Error)
		return false
	}
	png := pdf.ConvertImageToPNG(data, typ)
	if png == nil {
		fmt.Printf("FAIL %s convert: Go did not convert\n", name)
		return false
	}
	d := parsePNGMeta(png)
	if d.IHDR != php.IHDR || d.PLTE != php.PLTE || d.TRNS != php.TRNS {
		fmt.Printf("FAIL %s convert: structure ihdr %s/%s plte %s/%s trns %s/%s\n",
			name, d.IHDR, php.IHDR, d.PLTE, php.PLTE, d.TRNS, php.TRNS)
		return false
	}
	got := rgbaFromPNG(png)
	sum := sha1.Sum(got)
	gotSHA := hex.EncodeToString(sum[:])
	if gotSHA != php.PixSHA1 {
		gotHex := hex.EncodeToString(got)
		fmt.Printf("FAIL %s convert: %s\n", name, pixelDiff(gotHex, php.Pixels, php.W*4))
		return false
	}
	return true
}

// gdDiff describes the first difference between two GD dumps.
func gdDiff(php, goD *gdDump) string {
	switch {
	case php.W != goD.W || php.H != goD.H:
		return fmt.Sprintf("size %dx%d vs %dx%d", php.W, php.H, goD.W, goD.H)
	case php.Truecolor != goD.Truecolor:
		return fmt.Sprintf("truecolor %v vs %v", php.Truecolor, goD.Truecolor)
	case php.Transparent != goD.Transparent:
		return fmt.Sprintf("transparent %d vs %d", php.Transparent, goD.Transparent)
	case php.ColorsTotal != goD.ColorsTotal:
		return fmt.Sprintf("colorsTotal %d vs %d", php.ColorsTotal, goD.ColorsTotal)
	case php.Palette != goD.Palette:
		return fmt.Sprintf("palette %s vs %s", php.Palette, goD.Palette)
	}
	if php.Pixels != "" && goD.Pixels != "" {
		bytesPerPixel := 4
		if !php.Truecolor {
			bytesPerPixel = 1
		}
		return pixelDiff(goD.Pixels, php.Pixels, php.W*bytesPerPixel)
	}
	return fmt.Sprintf("pixsha1 %s vs %s", goD.PixSHA1, php.PixSHA1)
}

// pixelDiff describes the first differing pixel of two hex dumps (rowWidth
// is one row's bytes).
func pixelDiff(gotHex, wantHex string, rowBytes int) string {
	got, _ := hex.DecodeString(gotHex)
	want, _ := hex.DecodeString(wantHex)
	n := min(len(got), len(want))
	for i := 0; i < n; i++ {
		if got[i] != want[i] {
			bpp := 4
			if rowBytes > 0 {
				px := i / bpp
				return fmt.Sprintf("byte %d (pixel %d,%d) got %s want %s", i, px%(rowBytes/bpp), px/(rowBytes/bpp),
					hex.EncodeToString(got[i:min(n, i+bpp)]), hex.EncodeToString(want[i:min(n, i+bpp)]))
			}
		}
	}
	return fmt.Sprintf("length %d vs %d", len(got), len(want))
}

// rgbaFromPNG decodes a PNG to straight (non-premultiplied) RGBA bytes.
func rgbaFromPNG(png []byte) []byte {
	img, err := pngDecode(png)
	if err != nil {
		return nil
	}
	b := img.Bounds()
	out := make([]byte, b.Dx()*b.Dy()*4)
	i := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := color.NRGBAModel.Convert(img.At(x, y)).(color.NRGBA)
			out[i] = c.R
			out[i+1] = c.G
			out[i+2] = c.B
			out[i+3] = c.A
			i += 4
		}
	}
	return out
}

func pngDecode(data []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

// parsePNGMeta reads the IHDR and the PLTE/tRNS chunks of a PNG.
func parsePNGMeta(png []byte) gdDump {
	var d gdDump
	d.IHDR = hex.EncodeToString(png[16:29])
	for p := 8; p+8 <= len(png); {
		n := int(uint32(png[p])<<24 | uint32(png[p+1])<<16 | uint32(png[p+2])<<8 | uint32(png[p+3]))
		typ := string(png[p+4 : p+8])
		body := png[p+8 : min(len(png), p+8+n)]
		d.Chunks += typ
		switch typ {
		case "PLTE":
			d.PLTE = hex.EncodeToString(body)
		case "tRNS":
			d.TRNS = hex.EncodeToString(body)
		}
		p += n + 12
	}
	return d
}
