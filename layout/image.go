// This file ports FrameReflower/Image.php (replaced element sizing) and
// FrameReflower/ListBullet.php (list marker reflow).

package layout

import "math"

// imageReflow is FrameReflower\Image::reflow.
func (c *Context) imageReflow(f int32, block BlockFrame) {
	c.determineAbsoluteContainingBlock(f)

	// Counters and generated content
	c.setContent(f)

	c.resolveDimensions(f)
	c.resolveMargins(f)

	c.position(f)

	if block >= 0 && c.frame(f).IsInFlow() {
		c.addFrameToLine(block, f)
	}
}

// imageMinMaxContentWidth is Image::get_min_max_content_width.
func (c *Context) imageMinMaxContentWidth(f int32) (float64, float64) {
	// TODO: While the containing block is not set yet on the frame, it can
	// already be determined in some cases due to fixed dimensions on the
	// ancestor forming the containing block. In such cases, percentage
	// values could be resolved here
	style := c.styleOf(f)

	width, _ := c.calculateSize(f, nil, nil)
	minWidth := c.resolveMinWidth(f, nil)
	percentWidth := isPercent(stGet(style, "width")) ||
		isPercent(stGet(style, "max_width")) ||
		(strProp(style, "width") == "auto" &&
			(isPercent(stGet(style, "height")) || isPercent(stGet(style, "max_height"))))

	// Use the specified min width as minimum when width or max width depend
	// on the containing block and cannot be resolved yet. This mimics
	// browser behavior
	min := width
	if percentWidth {
		min = minWidth
	}
	max := width

	return phpFloat(min), phpFloat(max)
}

// calculateSize is Image::calculate_size: width and height, accounting for
// min/max constraints.
func (c *Context) calculateSize(f int32, cbw, cbh *float64) (any, any) {
	style := c.styleOf(f)

	computedWidth := stGet(style, "width")
	computedHeight := stGet(style, "height")

	var width any
	if cbw == nil && isPercent(computedWidth) {
		width = "auto"
	} else {
		w := 0.0
		if cbw != nil {
			w = *cbw
		}
		width = style.LengthInPt(computedWidth, &w)
	}
	var height any
	if cbh == nil && isPercent(computedHeight) {
		height = "auto"
	} else {
		h := 0.0
		if cbh != nil {
			h = *cbh
		}
		height = style.LengthInPt(computedHeight, &h)
	}
	minWidth := c.resolveMinWidth(f, cbw)
	maxWidth := c.resolveMaxWidth(f, cbw)
	minHeight := c.resolveMinHeight(f, cbh)
	maxHeight := c.resolveMaxHeight(f, cbh)

	if width == "auto" && height == "auto" {
		// Use intrinsic dimensions, resampled to pt
		imgWidth, imgHeight := c.intrinsicDimensions(f)
		w := c.resample(imgWidth)
		h := c.resample(imgHeight)

		// Resolve min/max constraints according to the constraint-violation
		// table in https://www.w3.org/TR/CSS21/visudet.html#min-max-widths
		maxWidth = math.Max(minWidth, maxWidth)
		maxHeight = math.Max(minHeight, maxHeight)

		if (w > maxWidth && h <= maxHeight) ||
			(w > maxWidth && h > maxHeight && maxWidth/w <= maxHeight/h) ||
			(w < minWidth && h > minHeight) ||
			(w < minWidth && h < minHeight && minWidth/w > minHeight/h) {
			width = clamp(w, minWidth, maxWidth)
			height = phpFloat(width) * (imgHeight / imgWidth)
			height = clamp(phpFloat(height), minHeight, maxHeight)
		} else {
			height = clamp(h, minHeight, maxHeight)
			width = phpFloat(height) * (imgWidth / imgHeight)
			width = clamp(phpFloat(width), minWidth, maxWidth)
		}
	} else if height == "auto" {
		// Width is fixed, scale height according to aspect ratio
		imgWidth, imgHeight := c.intrinsicDimensions(f)
		width = clamp(phpFloat(width), minWidth, maxWidth)
		height = phpFloat(width) * (imgHeight / imgWidth)
		height = clamp(phpFloat(height), minHeight, maxHeight)
	} else if width == "auto" {
		// Height is fixed, scale width according to aspect ratio
		imgWidth, imgHeight := c.intrinsicDimensions(f)
		height = clamp(phpFloat(height), minHeight, maxHeight)
		width = phpFloat(height) * (imgWidth / imgHeight)
		width = clamp(phpFloat(width), minWidth, maxWidth)
	} else {
		// Width and height are fixed
		width = clamp(phpFloat(width), minWidth, maxWidth)
		height = clamp(phpFloat(height), minHeight, maxHeight)
	}

	return width, height
}

// resolveDimensions is Image::resolve_dimensions.
func (c *Context) resolveDimensions(f int32) {
	style := c.styleOf(f)

	cbw, _ := c.frame(f).GetContainingBlock(2)
	cbh, _ := c.frame(f).GetContainingBlock(3)
	width, height := c.calculateSize(f, &cbw, &cbh)

	setAny(style, "width", width)
	setAny(style, "height", height)
}

// resolveMargins is Image::resolve_margins.
func (c *Context) resolveMargins(f int32) {
	// Only handle the inline case for now
	// https://www.w3.org/TR/CSS21/visudet.html#inline-replaced-width
	// https://www.w3.org/TR/CSS21/visudet.html#inline-replaced-height
	style := c.styleOf(f)

	if stGet(style, "margin_left") == "auto" {
		setAny(style, "margin_left", 0.0)
	}
	if stGet(style, "margin_right") == "auto" {
		setAny(style, "margin_right", 0.0)
	}
	if stGet(style, "margin_top") == "auto" {
		setAny(style, "margin_top", 0.0)
	}
	if stGet(style, "margin_bottom") == "auto" {
		setAny(style, "margin_bottom", 0.0)
	}
}

// intrinsicDimensions is FrameDecorator\Image::get_intrinsic_dimensions: the
// pixel dimensions of the resolved image (Image/Cache and
// Helpers::dompdf_getimagesize, resolved by the tree's image hook).
func (c *Context) intrinsicDimensions(f int32) (float64, float64) {
	url := c.frame(f).ImageURL
	if c.Tree.ResolveImage != nil {
		info := c.Tree.ResolveImage(url)
		return info.Width, info.Height
	}
	return 0, 0
}

// resample is FrameDecorator\Image::resample: pixel length to pt by DPI.
func (c *Context) resample(length float64) float64 {
	dpi := 96.0
	if c.Tree.StyleCfg != nil && c.Tree.StyleCfg.DPI != 0 {
		dpi = c.Tree.StyleCfg.DPI
	}
	return (length * 72) / dpi
}

// listBulletReflow is FrameReflower\ListBullet::reflow.
func (c *Context) listBulletReflow(f int32, block BlockFrame) {
	if block < 0 {
		return
	}

	style := c.styleOf(f)

	setAny(style, "width", c.Tree.BulletWidth(f))
	c.position(f)

	if strProp(style, "list_style_position") == "inside" {
		c.addFrameToLine(block, f)
	} else {
		c.addDanglingMarker(block, f)
	}
}
