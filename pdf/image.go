package pdf

import (
	"encoding/binary"
	"hash/fnv"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

type pngTransparency struct {
	typ     string // indexed or color-key
	data    int
	r, g, b int
}

type imageOptions struct {
	label        string
	data         []byte
	iw, ih       int
	typ          string // png or jpg
	channels     int
	bpc          int
	pdata        []byte
	color        string
	ncolor       int
	masked       bool
	isMask       bool
	transparency *pngTransparency
}

// readImageFile reads an image file given as a path or a file:// URL (PHP's
// fopen handles both).
func readImageFile(file string) ([]byte, error) {
	if strings.HasPrefix(strings.ToLower(file), "file://") {
		path := file[7:]
		if len(path) >= 3 && path[0] == '/' && path[2] == ':' {
			path = path[1:]
		}
		file = filepath.FromSlash(path)
	}
	return os.ReadFile(file)
}

func (c *Cpdf) oImageNew(id int, o imageOptions) {
	img := &imageObj{data: o.data}
	info := &img.info
	info.set("Type", "/XObject")
	info.set("Subtype", "/Image")
	info.set("Width", strconv.Itoa(o.iw))
	info.set("Height", strconv.Itoa(o.ih))
	if o.masked {
		info.set("SMask", strconv.Itoa(c.numObj-1)+" 0 R")
	}
	if o.typ != "png" {
		switch o.channels {
		case 1:
			info.set("ColorSpace", "/DeviceGray")
		case 4:
			info.set("ColorSpace", "/DeviceCMYK")
			info.set("Decode", "[1 0 1 0 1 0 1 0]")
		default:
			info.set("ColorSpace", "/DeviceRGB")
		}
		info.set("Filter", "/DCTDecode")
		info.set("BitsPerComponent", "8")
	} else {
		info.set("Filter", "/FlateDecode")
		info.set("DecodeParms", "<< /Predictor 15 /Colors "+strconv.Itoa(o.ncolor)+" /Columns "+strconv.Itoa(o.iw)+
			" /BitsPerComponent "+strconv.Itoa(o.bpc)+">>")
		mask := func() {
			if t := o.transparency; t != nil {
				switch t.typ {
				case "indexed":
					d := strconv.Itoa(t.data)
					info.set("Mask", " [ "+d+" "+d+"] ")
				case "color-key":
					r, g, b := strconv.Itoa(t.r), strconv.Itoa(t.g), strconv.Itoa(t.b)
					if len(o.pdata) > 0 {
						// Cpdf leaves the spaces out between components here
						info.set("Mask", " [ "+r+" "+r+g+" "+g+b+" "+b+" ] ")
					} else {
						info.set("Mask", " [ "+r+" "+r+" "+g+" "+g+" "+b+" "+b+" ] ")
					}
				}
			}
		}
		switch {
		case o.isMask:
			info.set("ColorSpace", "/DeviceGray")
		case len(o.pdata) > 0:
			c.numObj++
			pal := c.oContentsNew(c.numObj, 0, false)
			pal.c = o.pdata
			info.set("ColorSpace", " [ /Indexed /DeviceRGB "+PHPFloat(float64(len(o.pdata))/3-1)+" "+
				strconv.Itoa(c.numObj)+" 0 R ]")
			mask()
		default:
			mask()
			info.set("ColorSpace", "/"+o.color)
		}
		info.set("BitsPerComponent", strconv.Itoa(o.bpc))
	}
	c.setObject(id, img)
	p := c.pagesObj(c.currentNode)
	p.xObjects = append(p.xObjects, xobjRef{objNum: id, label: o.label})
	c.oProcsetAdd(c.procsetObjectID, "ImageC")
}

// ImageCached reports whether an image was already added under this key, as Cpdf::image_iscached.
func (c *Cpdf) ImageCached(name string) bool {
	_, ok := c.imagelist[name]
	return ok
}

func (c *Cpdf) placeImage(label string, x, y, w, h float64, trailingSpace bool) {
	c.addNums("\nq\n", "", w)
	c.addNums(" 0 0 ", " cm /"+label+" Do\nQ", h, x, y)
	if trailingSpace {
		c.addContent(" ")
	}
}

// AddImagePng draws an image the caller encoded as PNG, under a cache key, as Cpdf::addImagePng does with the
// PNG it gets from GD. When the key is cached the data isn't needed.
func (c *Cpdf) AddImagePng(png []byte, key string, x, y, w, h float64, isMask, mask bool) {
	if c.ImageCached(key) {
		png = nil
	} else if len(png) == 0 {
		c.addMessage("PNG error - (" + key + ") trouble writing file from GD")
		return
	}
	c.addPngFromBuf(png, key, x, y, w, h, isMask, mask)
}

// AddPngFromFile draws a PNG file. Images with an alpha channel (and palette images other than 4-bit ones) are
// split into a soft mask and an RGB image, as Cpdf does with GD.
func (c *Cpdf) AddPngFromFile(file string, x, y, w, h float64) {
	if pair, ok := c.imageAlphaList[file]; ok {
		if pair[0] != "" {
			c.addPngFromBuf(nil, pair[0], x, y, w, h, true, false)
		}
		c.addPngFromBuf(nil, pair[1], x, y, w, h, false, true)
		return
	}
	if _, ok := c.imagelist[file]; ok {
		c.addPngFromBuf(nil, file, x, y, w, h, false, false)
		return
	}
	data, err := readImageFile(file)
	if err != nil || len(data) < 29 {
		return
	}
	// Opaque PNGs go in as they are, skipping the GD round trip: same pixels
	// (see directPNG), not dompdf's objects
	if ImageShortcuts && directPNGCached(data) {
		c.addPngFromBuf(data, file, x, y, w, h, false, false)
		return
	}
	bitDepth, colorType := data[24], data[25]
	isAlpha := colorType == 4 || colorType == 6 || colorType == 3 && bitDepth != 4
	if isAlpha {
		c.addImagePngAlpha(data, file, x, y, w, h)
		return
	}
	conv := convCache.get(data, convertPlainPNG)
	if conv == nil {
		return
	}
	c.addPngFromBuf(conv.plain, file, x, y, w, h, false, false)
}

// convertPlainPNG is the GD round trip of addImagePng for a PNG without an
// alpha channel: decode, fill, copy and encode again.
func convertPlainPNG(data []byte) *pngConverted {
	src := gdCreateFromPNG(data)
	if src == nil {
		return nil
	}
	n := src.w * src.h
	pix := make([]int32, n)
	fill := gdTrueColorAlpha(255, 255, 255, 0)
	transparent := -1
	if src.transparent >= 0 {
		var r, g, b int
		if src.trueColor {
			t := int32(src.transparent)
			r, g, b = gdGetRed(t), gdGetGreen(t), gdGetBlue(t)
		} else {
			r, g, b = src.red[src.transparent], src.green[src.transparent], src.blue[src.transparent]
		}
		fill = gdTrueColorAlpha(r, g, b, 0)
		transparent = int(fill)
	}
	for i := range pix {
		pix[i] = fill
	}
	src.copyTo(pix)
	return &pngConverted{plain: truecolorPNG(src.w, src.h, pix, transparent)}
}

func (c *Cpdf) tempImageName() string {
	c.tempImages++
	return c.tmp + "/cpdf_img_" + strconv.Itoa(c.tempImages) + ".png"
}

func (c *Cpdf) addImagePngAlpha(data []byte, file string, x, y, w, h float64) {
	conv := convCache.get(data, splitAlphaPNG)
	if conv == nil {
		return
	}

	alphaName, plainName := c.tempImageName(), c.tempImageName()
	c.imageAlphaList[file] = [2]string{alphaName, plainName}
	c.addPngFromBuf(conv.mask, alphaName, x, y, w, h, true, false)
	c.addPngFromBuf(conv.plain, plainName, x, y, w, h, false, true)
}

// splitAlphaPNG is the conversion of addImagePngAlpha: the soft-mask and
// colour planes of a PNG with an alpha channel or a palette.
func splitAlphaPNG(data []byte) *pngConverted {
	img := gdCreateFromPNG(data)
	if img == nil {
		return nil
	}
	eightBit := data[25]&4 != 4 // the header's colour type
	n := img.w * img.h
	alpha := make([]byte, n)
	// Cpdf caches the opaque colours by "$r$g$b" without separators, so (12, 40, 200) and (124, 0, 200) share a
	// key and get whichever came first; it walks the pixels column by column
	allocated := map[string]int32{}
	var key []byte
	for x := 0; x < img.w; x++ {
		for y := 0; y < img.h; y++ {
			i := y*img.w + x
			r, g, b, a := img.colorAt(i)
			if eightBit {
				v := math.Round(math.Pow(float64((127-a)*255)/127/255, 2.2) * 255)
				alpha[i] = byte(int(v))
				continue
			}
			alpha[i] = byte((127 - a) * 2)
			key = strconv.AppendInt(key[:0], int64(r), 10)
			key = strconv.AppendInt(key, int64(g), 10)
			key = strconv.AppendInt(key, int64(b), 10)
			col, ok := allocated[string(key)]
			if !ok {
				col = gdTrueColorAlpha(r, g, b, 0)
				allocated[string(key)] = col
			}
			img.tpixels[i] = col
		}
	}
	plain := make([]int32, n) // imagecreatetruecolor: opaque black
	img.copyTo(plain)

	return &pngConverted{mask: maskPNG(img.w, img.h, alpha), plain: truecolorPNG(img.w, img.h, plain, -1)}
}

// addPngFromBuf adds a PNG from memory under the key file, as Cpdf::addPngFromBuf. With isMask set it's only
// stored (as a soft mask for the next image); with mask set it uses the previous image as its soft mask.
func (c *Cpdf) addPngFromBuf(data []byte, file string, x, y, w, h float64, isMask, mask bool) {
	var iw, ih int
	var label string
	if e, ok := c.imagelist[file]; ok {
		iw, ih, label = e.w, e.h, e.label
	} else {
		if data == nil {
			c.addMessage("addPngFromBuf error - data not present!")
			return
		}
		errormsg := ""
		if len(data) < 8 || string(data[:8]) != "\x89PNG\r\n\x1a\n" {
			errormsg = "this file does not have a valid header"
		}
		var bitDepth, colorType, interlace int
		var idata, pdata []byte
		var trans *pngTransparency
		haveHeader := false
		if errormsg == "" {
			for p := 8; p+8 <= len(data); {
				chunkLen := int(binary.BigEndian.Uint32(data[p:]))
				typ := string(data[p+4 : p+8])
				end := min(len(data), p+8+chunkLen)
				body := data[p+8 : end]
				switch typ {
				case "IHDR":
					iw = int(binary.BigEndian.Uint32(body))
					ih = int(binary.BigEndian.Uint32(body[4:]))
					bitDepth = int(body[8])
					colorType = int(body[9])
					interlace = int(body[12])
					haveHeader = true
					if body[10] != 0 {
						errormsg = "unsupported compression method"
					}
					if body[11] != 0 {
						errormsg = "unsupported filter method"
					}
				case "PLTE":
					pdata = append(pdata, body...)
				case "IDAT":
					idata = append(idata, body...)
				case "tRNS":
					switch colorType {
					case 3:
						t := 0
						// Cpdf reads one byte past the chunk, into its CRC
						for i := chunkLen; i >= 0; i-- {
							if p+8+i < len(data) && data[p+8+i] == 0 {
								t = i
							}
						}
						trans = &pngTransparency{typ: "indexed", data: t}
					case 0:
						trans = &pngTransparency{typ: "indexed", data: int(data[p+9])}
					case 2:
						trans = &pngTransparency{typ: "color-key",
							r: int(binary.BigEndian.Uint16(body)),
							g: int(binary.BigEndian.Uint16(body[2:])),
							b: int(binary.BigEndian.Uint16(body[4:]))}
					}
				}
				p += chunkLen + 12
			}
			if !haveHeader {
				errormsg = "information header is missing"
			}
			if haveHeader && interlace != 0 {
				errormsg = "There appears to be no support for interlaced images in pdf."
			}
		}
		if errormsg == "" && bitDepth > 8 {
			errormsg = "only bit depth of 8 or less is supported"
		}
		var color string
		var ncolor int
		if errormsg == "" {
			switch colorType {
			case 3:
				color, ncolor = "DeviceRGB", 1
			case 2:
				color, ncolor = "DeviceRGB", 3
			case 0:
				color, ncolor = "DeviceGray", 1
			default:
				errormsg = "transparency alpha channel not supported, transparency only supported for palette images."
			}
		}
		if errormsg != "" {
			c.addMessage("PNG error - (" + file + ") " + errormsg)
			return
		}
		c.numImages++
		label = "I" + strconv.Itoa(c.numImages)
		c.numObj++
		c.oImageNew(c.numObj, imageOptions{label: label, data: idata, bpc: bitDepth, pdata: pdata, iw: iw, ih: ih,
			typ: "png", color: color, ncolor: ncolor, masked: mask, isMask: isMask, transparency: trans})
		c.imagelist[file] = imageEntry{label: label, w: iw, h: ih}
	}
	if isMask {
		return
	}
	if w <= 0 && h <= 0 {
		w, h = float64(iw), float64(ih)
	}
	if w <= 0 {
		w = h / float64(ih) * float64(iw)
	}
	if h <= 0 {
		h = w * float64(ih) / float64(iw)
	}
	c.placeImage(label, x, y, w, h, false)
}

// AddJpegFromFile draws a JPEG file, embedding it as is.
func (c *Cpdf) AddJpegFromFile(file string, x, y, w, h float64) {
	var iw, ih, channels int
	var data []byte
	if e, ok := c.imagelist[file]; ok {
		iw, ih, channels = e.w, e.h, e.c
	} else {
		var err error
		data, err = readImageFile(file)
		if err != nil {
			return
		}
		var ok bool
		iw, ih, channels, ok = jpegSize(data)
		if !ok {
			return
		}
	}
	if w <= 0 && h <= 0 {
		w = float64(iw)
	}
	if w == 0 {
		w = h / float64(ih) * float64(iw)
	}
	if h == 0 {
		h = w * float64(ih) / float64(iw)
	}

	var label string
	if e, ok := c.imagelist[file]; ok {
		label = e.label
	} else {
		c.numImages++
		label = "I" + strconv.Itoa(c.numImages)
		c.numObj++
		c.oImageNew(c.numObj, imageOptions{label: label, data: data, iw: iw, ih: ih, channels: channels, typ: "jpg"})
		c.imagelist[file] = imageEntry{label: label, w: iw, h: ih, c: channels}
	}
	c.placeImage(label, x, y, w, h, true)
}

// jpegSize reads a JPEG's size and number of components from its SOF marker, as getimagesize().
func jpegSize(d []byte) (w, h, channels int, ok bool) {
	if len(d) < 4 || d[0] != 0xFF || d[1] != 0xD8 {
		return 0, 0, 0, false
	}
	p := 2
	for p+4 <= len(d) {
		if d[p] != 0xFF {
			p++
			continue
		}
		m := d[p+1]
		if m == 0xFF {
			p++
			continue
		}
		if m == 0xD8 || m == 0x01 || m >= 0xD0 && m <= 0xD7 {
			p += 2
			continue
		}
		if m == 0xD9 || m == 0xDA {
			return 0, 0, 0, false
		}
		segLen := int(binary.BigEndian.Uint16(d[p+2:]))
		if m >= 0xC0 && m <= 0xCF && m != 0xC4 && m != 0xC8 && m != 0xCC {
			if p+10 > len(d) {
				return 0, 0, 0, false
			}
			h = int(binary.BigEndian.Uint16(d[p+5:]))
			w = int(binary.BigEndian.Uint16(d[p+7:]))
			channels = int(d[p+9])
			return w, h, channels, true
		}
		p += 2 + segLen
	}
	return 0, 0, 0, false
}

// ImageShortcuts turns on the image paths that leave Cpdf's objects for the
// same pixels: opaque PNGs embedded with their own data (directPNG) and
// uniform soft masks written as one pixel (maskPNG). On by default; the
// replay gate turns it off to check Cpdf's own image objects byte for byte.
var ImageShortcuts = true

// directVerdicts caches directPNG per content across documents, so a warm
// worker validates each logo once. The entries are tiny; the map is dropped
// past directVerdictLimit entries (unique per-shipment barcodes would
// otherwise grow it without bound).
var (
	directVerdicts     sync.Map // directKey -> bool
	directVerdictCount atomic.Int64
)

const directVerdictLimit = 1 << 16

type directKey struct {
	hash uint64
	size int
}

func directPNGCached(data []byte) bool {
	// most PNGs that do not qualify say so in their header or chunk list:
	// skip hashing them
	if !directPNGPossible(data) {
		return false
	}
	h := fnv.New64a()
	h.Write(data)
	key := directKey{hash: h.Sum64(), size: len(data)}
	if v, ok := directVerdicts.Load(key); ok {
		return v.(bool)
	}
	v := directPNG(data)
	if directVerdictCount.Add(1) > directVerdictLimit {
		directVerdicts.Clear()
		directVerdictCount.Store(1)
	}
	directVerdicts.Store(key, v)
	return v
}

// maskPNG encodes the soft-mask plane. A uniform mask (an RGBA image whose
// every pixel is opaque gives 254 everywhere, Cpdf's 7-bit alpha) is written
// as a single pixel of that value: PDF maps a soft mask onto the image's unit
// square whatever its dimensions, so it renders identically to the full-size
// plane, without building or deflating it. Cpdf writes the full plane.
func maskPNG(w, h int, alpha []byte) []byte {
	if ImageShortcuts && len(alpha) > 0 {
		v := alpha[0]
		uniform := true
		for _, a := range alpha {
			if a != v {
				uniform = false
				break
			}
		}
		if uniform {
			return encodePNG(1, 1, 0, alpha[:1], nil)
		}
	}
	return encodePNG(w, h, 0, alpha, nil)
}
