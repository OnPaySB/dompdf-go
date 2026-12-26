// This file ports AbstractRenderer::_background_image and
// _resize_background_image.

package render

import (
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/onpaysb/dompdf-go/pdf"
	"github.com/onpaysb/dompdf-go/style"
)

// ImageSource is a resolved image: Image/Cache::resolve_url's file and type
// and Helpers::dompdf_getimagesize's size, with the file's contents.
type ImageSource struct {
	URL           string
	Type          string
	Width, Height float64
	Data          []byte
	Broken        bool
}

// isPercent is Helpers::is_percent.
func isPercent(v any) bool {
	s, ok := v.(string)
	return ok && strings.Contains(s, "%")
}

// phpFloatKey is a number as implode() stringifies it in the background
// cache key.
func phpFloatKey(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'G', 14, 64)
}

// backgroundImage is AbstractRenderer::_background_image.
func (r *Renderer) backgroundImage(urlV any, x, y, width, height float64, st *style.Style) {
	url, _ := urlV.(string)

	if width == 0 || height == 0 {
		return
	}

	boxWidth := width
	boxHeight := height

	if r.opts.ResolveImage == nil {
		return
	}
	src := r.opts.ResolveImage(url)
	if src.Broken {
		return
	}
	img := src.URL

	imgW, imgH := src.Width, src.Height
	if imgW == 0 || imgH == 0 {
		return
	}

	orgImgW, orgImgH := imgW, imgH

	repeat := str(st, "background_repeat")
	dpi := r.opts.DPI

	// Bottom-left corner of the background, in pixels
	bgWidth := phpRound(width * float64(dpi) / 72)
	bgHeight := phpRound(height * float64(dpi) / 72)

	imgW, imgH = resizeBackgroundImage(imgW, imgH, bgWidth, bgHeight, get(st, "background_size"), dpi)

	pos, _ := get(st, "background_position").([2]style.Value)
	var bgX, bgY float64

	if isPercent(pos[0]) {
		p := phpNumericString(strings.TrimSuffix(pos[0].(string), "%")) / 100.0
		x1 := p * imgW
		x2 := p * bgWidth
		bgX = x2 - x1
	} else {
		bgX = num(st.LengthInPt(pos[0], nil)) * float64(dpi) / 72
	}

	bgX = phpRound(bgX + num(st.LengthInPt(get(st, "border_left_width"), nil))*float64(dpi)/72)

	if isPercent(pos[1]) {
		p := phpNumericString(strings.TrimSuffix(pos[1].(string), "%")) / 100.0
		y1 := p * imgH
		y2 := p * bgHeight
		bgY = y2 - y1
	} else {
		bgY = num(st.LengthInPt(pos[1], nil)) * float64(dpi) / 72
	}

	bgY = phpRound(bgY + num(st.LengthInPt(get(st, "border_top_width"), nil))*float64(dpi)/72)

	// Since the background is clipped by the box, the image dimensions are
	// adjusted to the box size where it doesn't repeat
	if repeat != "repeat" && repeat != "repeat-x" {
		if bgX < 0 {
			bgWidth = imgW + bgX
		} else {
			x += (bgX * 72) / float64(dpi)
			bgWidth = bgWidth - bgX
			if bgWidth > imgW {
				bgWidth = imgW
			}
			bgX = 0
		}

		if bgWidth <= 0 {
			return
		}

		width = bgWidth * 72 / float64(dpi)
	} else {
		if bgX < 0 {
			bgX = -float64(phpMod(-bgX, imgW))
		} else {
			bgX = float64(phpMod(bgX, imgW))
			if bgX > 0 {
				bgX -= imgW
			}
		}
	}

	if repeat != "repeat" && repeat != "repeat-y" {
		if bgY < 0 {
			bgHeight = imgH + bgY
		} else {
			y += (bgY * 72) / float64(dpi)
			bgHeight = bgHeight - bgY
			if bgHeight > imgH {
				bgHeight = imgH
			}
			bgY = 0
		}
		if bgHeight <= 0 {
			return
		}
		height = bgHeight * 72 / float64(dpi)
	} else {
		if bgY < 0 {
			bgY = -float64(phpMod(-bgY, imgH))
		} else {
			bgY = float64(phpMod(bgY, imgH))
			if bgY > 0 {
				bgY -= imgH
			}
		}
	}

	// Optimization to avoid multiple times rendering the same image
	if repeat == "repeat" && bgY <= 0 && imgH+bgY >= bgHeight {
		repeat = "repeat-x"
	}

	if repeat == "repeat" && bgX <= 0 && imgW+bgX >= bgWidth {
		repeat = "repeat-y"
	}

	if (repeat == "repeat-x" && bgX <= 0 && imgW+bgX >= bgWidth) ||
		(repeat == "repeat-y" && bgY <= 0 && imgH+bgY >= bgHeight) {
		repeat = "no-repeat"
	}

	// A JPEG or PNG shown whole (no repeat, no crop: the canvas is the image at
	// its CSS size) goes in as itself, scaled and placed by the PDF, instead of
	// GD's resampled copy saved as PNG: same picture at any position and
	// background-size, none of the decode, resample and encode. dompdf's own
	// output varies with GD or Imagick, so GD's pixels are not the bar (PLAN.md
	// M20); a cropped image keeps the GD path, as embedding all of it to show
	// part would grow the PDF
	if pdf.ImageShortcuts && (src.Type == "jpeg" || src.Type == "png") && repeat == "no-repeat" &&
		bgX == 0 && bgY == 0 && imgW == bgWidth && imgH == bgHeight &&
		!(r.opts.ImageByteSizeLimit > 0 && (bgWidth*bgHeight*4*4 > float64(r.opts.ImageByteSizeLimit) ||
			(imgW != orgImgW || imgH != orgImgH) && imgW*imgH*4*4 > float64(r.opts.ImageByteSizeLimit))) {
		r.canvas.ClippingRectangle(x, y, boxWidth, boxHeight)
		r.canvas.Image(img, x, y, width, height)
		r.canvas.ClippingEnd()
		return
	}

	key := strings.Join([]string{
		phpFloatKey(bgWidth), phpFloatKey(bgHeight), phpFloatKey(imgW), phpFloatKey(imgH),
		phpFloatKey(bgX), phpFloatKey(bgY), repeat,
	}, "_")
	cpdfKey := img + "_" + key
	tmpFile, hasTmp := r.tempImages[img+"\x00"+key]
	cached := r.canvas.PDF().ImageCached(cpdfKey) || hasTmp

	var png []byte
	cpdfFromGd := true
	if !cached {
		if r.opts.ImageByteSizeLimit > 0 && bgWidth*bgHeight*4*4 > float64(r.opts.ImageByteSizeLimit) {
			r.warn("Background image dimensions are too large to be rendered (calculated size: " +
				mbString(bgWidth*bgHeight*4*4) + " MB).")
			return
		}
		if src.Type == "png" {
			cpdfFromGd = false
		}
		if r.opts.ImageByteSizeLimit > 0 && (imgW != orgImgW || imgH != orgImgH) && imgW*imgH*4*4 > float64(r.opts.ImageByteSizeLimit) {
			r.warn("Background image is too large to be rendered (calculated size: " +
				mbString(imgW*imgH*4*4) + " MB).")
			return
		}
		var ok bool
		png, ok = pdf.BackgroundTile(src.Data, src.Type, int(orgImgW), int(orgImgH), int(imgW), int(imgH),
			int(bgWidth), int(bgHeight), int(bgX), int(bgY), repeat)
		if !ok {
			return
		}

		if !cpdfFromGd {
			f, err := os.CreateTemp(r.opts.TempDir, "bg_dompdf_img_*.png")
			if err != nil {
				return
			}
			f.Write(png)
			f.Close()
			tmpFile = f.Name()
			r.tempImages[img+"\x00"+key] = tmpFile
			r.TempFiles = append(r.TempFiles, tmpFile)
		}
	} else {
		cpdfFromGd = !hasTmp
	}

	r.canvas.ClippingRectangle(x, y, boxWidth, boxHeight)

	if cpdfFromGd {
		r.canvas.CpdfAddImagePng(png, cpdfKey, x, r.canvas.Height()-y-height, width, height)
	} else {
		r.canvas.Image(tmpFile, x, y, width, height)
	}

	r.canvas.ClippingEnd()
}

// phpMod is PHP's % on floats: both operands truncated to integers.
func phpMod(a, b float64) int64 {
	bi := int64(b)
	if bi == 0 {
		panic("Modulo by zero")
	}
	return int64(a) % bi
}

// resizeBackgroundImage is AbstractRenderer::_resize_background_image.
func resizeBackgroundImage(imgWidth, imgHeight, containerWidth, containerHeight float64, bgResize any, dpi int) (float64, float64) {
	var newW, newH float64

	if arr, ok := bgResize.([2]style.Value); ok {
		isAutoWidth := arr[0] == "auto"
		if isAutoWidth {
			newW = imgWidth
		} else if isPercent(arr[0]) {
			newW = phpRound((containerWidth / 100) * phpNumericString(strings.TrimSuffix(arr[0].(string), "%")))
		} else {
			newW = phpRound(num(arr[0]) * float64(dpi) / 72)
		}

		isAutoHeight := arr[1] == "auto"
		if isAutoHeight {
			newH = imgHeight
		} else if isPercent(arr[1]) {
			newH = phpRound((containerHeight / 100) * phpNumericString(strings.TrimSuffix(arr[1].(string), "%")))
		} else {
			newH = phpRound(num(arr[1]) * float64(dpi) / 72)
		}

		// if one of both was set to auto the other one needs to scale
		// proportionally
		if isAutoWidth != isAutoHeight {
			if isAutoHeight {
				newH = phpRound(newW * (imgHeight / imgWidth))
			} else {
				newW = phpRound(newH * (imgWidth / imgHeight))
			}
		}
		return newW, newH
	}

	containerRatio := containerHeight / containerWidth

	if bgResize == "cover" || bgResize == "contain" {
		imgRatio := imgHeight / imgWidth

		if (bgResize == "cover" && containerRatio > imgRatio) ||
			(bgResize == "contain" && containerRatio < imgRatio) {
			newH = containerHeight
			newW = phpRound(containerHeight / imgRatio)
		} else {
			newW = containerWidth
			newH = phpRound(containerWidth * imgRatio)
		}
	} else {
		newW = imgWidth
		newH = imgHeight
	}

	return newW, newH
}
