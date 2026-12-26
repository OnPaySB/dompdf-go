package pdfnorm

import (
	"fmt"
	"strings"

	"github.com/onpaysb/dompdf-go/harness/pdfread"
)

// pixelText identifies a Flate-encoded (or unencoded) grey, RGB or indexed
// image by its final pixels: every sample expanded to 8-bit RGB, the soft
// mask applied as alpha, and an all-opaque soft mask treated as none. Two
// images that render the same compare equal whatever their encoding: an
// 8-bit RGB image with an all-opaque soft mask (dompdf's GD round trip of a
// palette PNG) and the same PNG embedded as a 1-bit indexed image. It reports
// false for anything it does not model (JPEG, Decode arrays, image masks,
// other colour spaces), which keeps the structural description.
func (n *normalizer) pixelText(s *pdfread.Stream) (string, bool) {
	rgb, w, h, ok := n.imageRGB(s)
	if !ok {
		return "", false
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%dx%d", w, h)
	for _, k := range []pdfread.Name{"Mask", "Interpolate"} {
		if v, ok := s.Dict[k]; ok {
			fmt.Fprintf(&b, " %s=%s", k, pdfread.Format(resolveDeep(n.doc, v, 0)))
		}
	}
	if sm, ok := n.doc.Resolve(s.Dict["SMask"]).(*pdfread.Stream); ok {
		alpha, aw, ah, ok := n.imageRGB(sm)
		if ok && aw == 1 && ah == 1 && (w != 1 || h != 1) {
			// a soft mask is mapped onto the image's unit square: one pixel
			// covers the whole image
			full := make([]byte, 0, w*h*3)
			for i := 0; i < w*h; i++ {
				full = append(full, alpha[0], alpha[1], alpha[2])
			}
			alpha, aw, ah = full, w, h
		}
		if !ok || aw != w || ah != h {
			return "", false
		}
		opaque := true
		for i := 0; i < len(alpha); i += 3 {
			if alpha[i] != 255 {
				opaque = false
				break
			}
		}
		if !opaque {
			a := make([]byte, 0, w*h)
			for i := 0; i < len(alpha); i += 3 {
				a = append(a, alpha[i])
			}
			rgb = append(rgb, a...)
			fmt.Fprintf(&b, " alpha")
		}
	}
	fmt.Fprintf(&b, " pixels=%s", shortHash(rgb))
	return b.String(), true
}

// imageRGB decodes an image to 8-bit RGB triples.
func (n *normalizer) imageRGB(s *pdfread.Stream) ([]byte, int, int, bool) {
	d := s.Dict
	if _, ok := d["Decode"]; ok {
		return nil, 0, 0, false
	}
	if _, ok := d["ImageMask"]; ok {
		return nil, 0, 0, false
	}
	for _, f := range asArray(n.doc.Resolve(d["Filter"])) {
		if name, _ := n.doc.Resolve(f).(pdfread.Name); name != "FlateDecode" {
			return nil, 0, 0, false
		}
	}
	wf, _ := pdfread.Number(n.doc.Resolve(d["Width"]))
	hf, _ := pdfread.Number(n.doc.Resolve(d["Height"]))
	bf, _ := pdfread.Number(n.doc.Resolve(d["BitsPerComponent"]))
	w, h, bpc := int(wf), int(hf), int(bf)
	if w <= 0 || h <= 0 || bpc != 1 && bpc != 2 && bpc != 4 && bpc != 8 {
		return nil, 0, 0, false
	}

	comps := 0
	var lookup []byte
	hival := 0
	switch cs := n.doc.Resolve(d["ColorSpace"]).(type) {
	case pdfread.Name:
		switch cs {
		case "DeviceGray":
			comps = 1
		case "DeviceRGB":
			comps = 3
		}
	case pdfread.Array:
		if len(cs) == 4 {
			kind, _ := n.doc.Resolve(cs[0]).(pdfread.Name)
			base, _ := n.doc.Resolve(cs[1]).(pdfread.Name)
			hv, _ := pdfread.Number(n.doc.Resolve(cs[2]))
			if kind == "Indexed" && base == "DeviceRGB" {
				comps, hival = 1, int(hv)
				switch l := n.doc.Resolve(cs[3]).(type) {
				case pdfread.String:
					lookup = l
				case *pdfread.Stream:
					lookup, _ = n.doc.Decode(l)
				}
				if len(lookup) < 3*(hival+1) {
					return nil, 0, 0, false
				}
			}
		}
	}
	if comps == 0 {
		return nil, 0, 0, false
	}

	data, err := n.doc.Decode(s)
	if err != nil {
		return nil, 0, 0, false
	}
	rowBytes := (w*comps*bpc + 7) / 8
	if len(data) < h*rowBytes {
		return nil, 0, 0, false
	}
	max := 1<<bpc - 1
	sample := func(row []byte, i int) int {
		if bpc == 8 {
			return int(row[i])
		}
		bit := i * bpc
		return int(row[bit/8]>>(8-bpc-bit%8)) & max
	}
	out := make([]byte, 0, w*h*3)
	for y := 0; y < h; y++ {
		row := data[y*rowBytes : (y+1)*rowBytes]
		for x := 0; x < w; x++ {
			switch {
			case lookup != nil:
				idx := sample(row, x)
				if idx > hival {
					return nil, 0, 0, false
				}
				out = append(out, lookup[idx*3], lookup[idx*3+1], lookup[idx*3+2])
			case comps == 1:
				v := byte(sample(row, x) * 255 / max)
				out = append(out, v, v, v)
			default:
				for c := 0; c < 3; c++ {
					out = append(out, byte(sample(row, x*3+c)*255/max))
				}
			}
		}
	}
	return out, w, h, true
}
