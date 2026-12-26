package pdfnorm

import (
	"bytes"
	"image"
	"image/jpeg"
	"math"
	"strings"

	"github.com/onpaysb/dompdf-go/harness/pdfread"
)

// ThumbSize is the side of the averaged grid an image is reduced to for the appearance check.
const ThumbSize = 64

// ThumbTol is the largest mean channel difference, in 8-bit levels, at which two images
// count as the same picture; ThumbCellTol caps any single grid cell. dompdf composites
// backgrounds through GD (resample, PNG) while dompdf-go may embed the original image, so
// such images are compared by appearance, not by pixels (PLAN.md, PDF-native backgrounds).
const (
	ThumbTol     = 2.0
	ThumbCellTol = 24
)

// thumb reduces an image to a ThumbSize×ThumbSize grid of RGB averages over white, with its
// soft mask as alpha. It reports nil for anything it can't decode.
func (n *normalizer) thumb(s *pdfread.Stream) []byte {
	rgb, w, h, ok := n.imageRGB(s)
	if !ok {
		rgb, w, h, ok = n.jpegRGB(s)
	}
	if !ok {
		return nil
	}
	var alpha []byte
	if sm, ok := n.doc.Resolve(s.Dict["SMask"]).(*pdfread.Stream); ok {
		a, aw, ah, ok := n.imageRGB(sm)
		if !ok || aw != w || ah != h {
			if !ok || aw != 1 || ah != 1 {
				return nil
			}
			a = bytes.Repeat(a[:3], w*h)
		}
		alpha = a
	}
	sums := make([]float64, ThumbSize*ThumbSize*3)
	counts := make([]float64, ThumbSize*ThumbSize)
	for y := 0; y < h; y++ {
		ty := y * ThumbSize / h
		for x := 0; x < w; x++ {
			c := ty*ThumbSize + x*ThumbSize/w
			i := (y*w + x) * 3
			r, g, b := float64(rgb[i]), float64(rgb[i+1]), float64(rgb[i+2])
			if alpha != nil {
				a := float64(alpha[i]) / 255
				r, g, b = r*a+255*(1-a), g*a+255*(1-a), b*a+255*(1-a)
			}
			sums[c*3] += r
			sums[c*3+1] += g
			sums[c*3+2] += b
			counts[c]++
		}
	}
	out := make([]byte, len(sums))
	for i := range sums {
		if k := counts[i/3]; k > 0 {
			out[i] = byte(math.Round(sums[i] / k))
		} else {
			out[i] = 255
		}
	}
	return out
}

// jpegRGB decodes a DCTDecode-only image to 8-bit RGB triples.
func (n *normalizer) jpegRGB(s *pdfread.Stream) ([]byte, int, int, bool) {
	filters := asArray(n.doc.Resolve(s.Dict["Filter"]))
	if len(filters) != 1 {
		return nil, 0, 0, false
	}
	if name, _ := n.doc.Resolve(filters[0]).(pdfread.Name); name != "DCTDecode" {
		return nil, 0, 0, false
	}
	if _, ok := s.Dict["Decode"]; ok {
		return nil, 0, 0, false
	}
	img, err := jpeg.Decode(bytes.NewReader(s.Raw))
	if err != nil {
		return nil, 0, 0, false
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	out := make([]byte, 0, w*h*3)
	switch m := img.(type) {
	case *image.Gray:
		for y := 0; y < h; y++ {
			for _, v := range m.Pix[y*m.Stride : y*m.Stride+w] {
				out = append(out, v, v, v)
			}
		}
	case *image.CMYK:
		// Adobe-style inverted CMYK would need the Decode array, which is excluded above
		return nil, 0, 0, false
	default:
		for y := b.Min.Y; y < b.Max.Y; y++ {
			for x := b.Min.X; x < b.Max.X; x++ {
				r, g, bb, _ := img.At(x, y).RGBA()
				out = append(out, byte(r>>8), byte(g>>8), byte(bb>>8))
			}
		}
	}
	return out, w, h, true
}

// sameAppearance reports whether two image lines place their image the same way and their
// thumbnails are within ThumbTol on average and ThumbCellTol per cell.
func sameAppearance(e, a Line, tol Tolerances) bool {
	if e.Thumb == nil || a.Thumb == nil || len(e.Thumb) != len(a.Thumb) {
		return false
	}
	ei, ai := strings.LastIndex(e.Text, " at="), strings.LastIndex(a.Text, " at=")
	if ei < 0 || ai < 0 || !equalText(Line{Kind: "at", Text: e.Text[ei:]}, Line{Kind: "at", Text: a.Text[ai:]}, tol) {
		return false
	}
	sum := 0
	for i := range e.Thumb {
		d := int(e.Thumb[i]) - int(a.Thumb[i])
		if d < 0 {
			d = -d
		}
		if d > ThumbCellTol {
			return false
		}
		sum += d
	}
	return float64(sum)/float64(len(e.Thumb)) <= ThumbTol
}
