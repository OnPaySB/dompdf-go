// This file ports Frame/Factory.php and the construction-time part of
// FrameDecorator/*.php: the display to decorator/positioner/reflower assignment,
// the decorator constructors' side effects, the root (Page) decoration, the
// list-item bullet insertion and AbstractFrameDecorator::create_anonymous_child.

package frame

import (
	"github.com/onpaysb/dompdf-go/css"
	"github.com/onpaysb/dompdf-go/html"
	"github.com/onpaysb/dompdf-go/style"
)

// Decorator is the FrameDecorator class assigned to a frame (the short class
// name in the dumps). The decorator chain of ListBulletImage (which wraps an
// Image decorator of the same frame) collapses to the outermost class.
type Decorator int

const (
	DecoratorNone Decorator = iota
	DecoratorBlock
	DecoratorImage
	DecoratorInline
	DecoratorListBullet
	DecoratorListBulletImage
	DecoratorNullFrameDecorator
	DecoratorPage
	DecoratorTable
	DecoratorTableCell
	DecoratorTableRow
	DecoratorTableRowGroup
	DecoratorText
)

// Name is the short class name (`short(get_class(...))` of the dumps).
func (d Decorator) Name() string {
	switch d {
	case DecoratorBlock:
		return "Block"
	case DecoratorImage:
		return "Image"
	case DecoratorInline:
		return "Inline"
	case DecoratorListBullet:
		return "ListBullet"
	case DecoratorListBulletImage:
		return "ListBulletImage"
	case DecoratorNullFrameDecorator:
		return "NullFrameDecorator"
	case DecoratorPage:
		return "Page"
	case DecoratorTable:
		return "Table"
	case DecoratorTableCell:
		return "TableCell"
	case DecoratorTableRow:
		return "TableRow"
	case DecoratorTableRowGroup:
		return "TableRowGroup"
	case DecoratorText:
		return "Text"
	}
	return "-"
}

// Positioner is the Positioner class assigned to a frame.
type Positioner int

const (
	PositionerNone Positioner = iota
	PositionerAbsolute
	PositionerBlock
	PositionerFixed
	PositionerInline
	PositionerListBullet
	PositionerNullPositioner
	PositionerTableCell
	PositionerTableRow
)

// Name is the short class name.
func (p Positioner) Name() string {
	switch p {
	case PositionerAbsolute:
		return "Absolute"
	case PositionerBlock:
		return "Block"
	case PositionerFixed:
		return "Fixed"
	case PositionerInline:
		return "Inline"
	case PositionerListBullet:
		return "ListBullet"
	case PositionerNullPositioner:
		return "NullPositioner"
	case PositionerTableCell:
		return "TableCell"
	case PositionerTableRow:
		return "TableRow"
	}
	return "-"
}

// Reflower is the FrameReflower class assigned to a frame.
type Reflower int

const (
	ReflowerNone Reflower = iota
	ReflowerBlock
	ReflowerImage
	ReflowerInline
	ReflowerListBullet
	ReflowerNullFrameReflower
	ReflowerPage
	ReflowerTable
	ReflowerTableCell
	ReflowerTableRow
	ReflowerTableRowGroup
	ReflowerText
)

// Name is the short class name.
func (r Reflower) Name() string {
	switch r {
	case ReflowerBlock:
		return "Block"
	case ReflowerImage:
		return "Image"
	case ReflowerInline:
		return "Inline"
	case ReflowerListBullet:
		return "ListBullet"
	case ReflowerNullFrameReflower:
		return "NullFrameReflower"
	case ReflowerPage:
		return "Page"
	case ReflowerTable:
		return "Table"
	case ReflowerTableCell:
		return "TableCell"
	case ReflowerTableRow:
		return "TableRow"
	case ReflowerTableRowGroup:
		return "TableRowGroup"
	case ReflowerText:
		return "Text"
	}
	return "-"
}

// Bullet constants of FrameDecorator\ListBullet.
const (
	BulletSize      = 0.35 // BULLET_SIZE
	BulletOffset    = 0.1  // BULLET_OFFSET
	BulletThickness = 0.04 // BULLET_THICKNESS
	MarkerIndent    = 0.52 // MARKER_INDENT
)

// FontMetrics is the measurement surface the decorator constructors need
// (FontMetrics::getTextWidth, getFontHeight and getFontBaseline).
type FontMetrics interface {
	TextWidth(text, font string, size, wordSpacing, charSpacing float64) float64
	FontHeight(font string, size float64) float64
	FontBaseline(font string, size float64) float64
}

// ImageInfo describes a resolved image (Image/Cache::resolve_url's result and
// Helpers::dompdf_getimagesize).
type ImageInfo struct {
	URL    string
	Width  float64
	Height float64
	Broken bool
}

// DecorateAll is render()'s decoration loop: decorate the root, then every
// frame in FrameTreeIterator order (depth-first pre-order over the tree as the
// decoration itself mutates it).
func (t *Tree) DecorateAll() {
	t.DecorateRoot(t.Root)
	stack := []int32{t.Root}
	for len(stack) > 0 {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if b != t.Root {
			t.DecorateFrame(b, t.Root)
		}
		// Push all children onto the stack in reverse order (FrameTreeIterator::next)
		if c := t.Frames[b].LastChild; c >= 0 {
			stack = append(stack, c)
			for c = t.Frames[c].PrevSibling; c >= 0; c = t.Frames[c].PrevSibling {
				stack = append(stack, c)
			}
		}
	}
}

// DecorateRoot is Factory::decorate_root: the root becomes a Page frame with a
// Page reflower and no positioner.
func (t *Tree) DecorateRoot(root int32) {
	f := &t.Frames[root]
	f.Decorator = DecoratorPage
	f.Positioner = PositionerNone
	f.Reflower = ReflowerPage
	// FrameDecorator/Page::__construct
	f.PageFull = false
	f.InTable = 0
	f.bottomPageSet = false
	f.Root = -1
}

// DecorateFrame is Factory::decorate_frame: assign the decorator, positioner
// and reflower by display type, run the decorator constructor's side effects
// and, for list-item, insert the list-bullet frame. Returns the frame, or -1
// when the frame is removed from the tree (display: none).
func (t *Tree) DecorateFrame(frame, root int32) int32 {
	f := &t.Frames[frame]
	st := f.Style
	display := displayOf(st, "display")

	var pos Positioner
	var dec Decorator
	var refl Reflower

	switch display {
	case "block":
		pos, dec, refl = PositionerBlock, DecoratorBlock, ReflowerBlock

	case "inline-block":
		pos, dec, refl = PositionerInline, DecoratorBlock, ReflowerBlock

	case "inline":
		pos = PositionerInline
		if f.IsTextNode() {
			dec, refl = DecoratorText, ReflowerText
		} else {
			dec, refl = DecoratorInline, ReflowerInline
		}

	case "table":
		pos, dec, refl = PositionerBlock, DecoratorTable, ReflowerTable

	case "inline-table":
		pos, dec, refl = PositionerInline, DecoratorTable, ReflowerTable

	case "table-row-group", "table-header-group", "table-footer-group":
		pos, dec, refl = PositionerNullPositioner, DecoratorTableRowGroup, ReflowerTableRowGroup

	case "table-row":
		pos, dec, refl = PositionerNullPositioner, DecoratorTableRow, ReflowerTableRow

	case "table-cell":
		pos, dec, refl = PositionerTableCell, DecoratorTableCell, ReflowerTableCell

	case "list-item":
		pos, dec, refl = PositionerBlock, DecoratorBlock, ReflowerBlock

	case "-dompdf-list-bullet":
		if displayOf(st, "list_style_position") == "inside" {
			pos = PositionerInline
		} else {
			pos = PositionerListBullet
		}
		if displayOf(st, "list_style_image") != "none" {
			dec = DecoratorListBulletImage
		} else {
			dec = DecoratorListBullet
		}
		refl = ReflowerListBullet

	case "-dompdf-image":
		pos, dec, refl = PositionerInline, DecoratorImage, ReflowerImage

	case "-dompdf-br":
		pos, dec, refl = PositionerInline, DecoratorInline, ReflowerInline

	default:
		// includes "none"
		if displayOf(st, "_dompdf_keep") != "yes" {
			// Remove the node and the frame
			t.RemoveChild(f.Parent, frame, true)
			return -1
		}
		pos, dec, refl = PositionerNullPositioner, DecoratorNullFrameDecorator, ReflowerNullFrameReflower
	}

	// Handle CSS position
	position := displayOf(st, "position")
	if position == "absolute" {
		pos = PositionerAbsolute
	} else if position == "fixed" {
		pos = PositionerFixed
	}

	// Handle nodeName
	node := f.Node
	if t.Doc.Nodes[node].Type == html.ElementNode && t.Doc.Nodes[node].Name == "img" {
		st.SetProp("display", "-dompdf-image", false, true)
		dec, refl = DecoratorImage, ReflowerImage
	}

	// new $decorator($frame, $dompdf): set_decorator, then the constructor side
	// effects (the constructor reads the decorator kind in the ListBulletImage
	// fallbacks, as PHP does through parent::get_width)
	f.Decorator = dec
	t.decorateConstructor(frame, dec)

	f.Positioner = pos
	f.Reflower = refl
	f.Root = root

	if display == "list-item" {
		// Insert a list-bullet frame
		bulletNode := t.Doc.NewElement("bullet", nil) // arbitrary choice
		b := t.newFrame(bulletNode)

		node := f.Node
		parentNode := t.Doc.Nodes[node].Parent
		if parentNode >= 0 && t.Doc.Nodes[parentNode].Type == html.ElementNode {
			if !hasAttr(t.Doc, parentNode, "dompdf-children-count") {
				count := 0
				for c := t.Doc.Nodes[parentNode].FirstChild; c >= 0; c = t.Doc.Nodes[c].NextSibling {
					if t.Doc.Nodes[c].Type == html.ElementNode && t.Doc.Nodes[c].Name == "li" {
						count++
					}
				}
				setAttr(t.Doc, parentNode, "dompdf-children-count", itoa(count))
			}

			var index string
			if value := getAttr(t.Doc, node, "value"); isNumeric(value) {
				index = itoa(phpIntval(value))
			} else {
				if !hasAttr(t.Doc, parentNode, "dompdf-counter") {
					if hasAttr(t.Doc, parentNode, "start") {
						index = getAttr(t.Doc, parentNode, "start")
					} else {
						index = "1"
					}
				} else {
					index = itoa(phpIntval(getAttr(t.Doc, parentNode, "dompdf-counter")) + 1)
				}
			}
			setAttr(t.Doc, parentNode, "dompdf-counter", index)
			setAttr(t.Doc, bulletNode, "dompdf-counter", index)
		}

		newStyle := style.New(t.StyleCfg, int(css.OrigAuthor))
		newStyle.SetProp("display", "-dompdf-list-bullet", false, true)
		newStyle.Inherit(st)
		t.Frames[b].Style = newStyle

		t.PrependChild(frame, t.DecorateFrame(b, root), true)
	}

	return frame
}

// decorateConstructor is the construction-time work of the decorator classes
// (their __construct methods).
func (t *Tree) decorateConstructor(frame int32, dec Decorator) {
	f := &t.Frames[frame]
	switch dec {

	case DecoratorBlock:
		// __construct: $this->_line_boxes = [new LineBox($this)]; the line box
		// itself is M9 (LineBox::__construct reads float offsets).
		f.CurrentLine = 0

	case DecoratorText:
		if !f.IsTextNode() {
			panic("Text_Decorator can only be applied to #text nodes.")
		}
		f.TextSpacing = 0.0

	case DecoratorNullFrameDecorator:
		st := f.Style
		st.SetProp("width", "0", false, true)
		st.SetProp("height", "0", false, true)
		st.SetProp("margin", "0", false, true)
		st.SetProp("padding", "0", false, true)

	case DecoratorImage:
		t.resolveImage(frame)

	case DecoratorListBullet:
		// __construct: parent::__construct only

	case DecoratorListBulletImage:
		// __construct: an Image decorator wraps the same frame (the chain
		// collapses here), then the image is resampled to its auto size
		st := f.Style
		url := displayOf(st, "list_style_image")
		setAttr(t.Doc, f.Node, "src", url)
		t.resolveImage(frame)
		if info := t.imageInfo(f.ImageURL); info.Broken {
			f.ImageWidth = listBulletWidth(st)
			f.ImageHeight = listBulletHeight(st)
		} else {
			f.ImageWidth = t.resample(info.Width)
			f.ImageHeight = t.resample(info.Height)
		}

	case DecoratorTableCell:
		f.ContentHeight = 0.0

	case DecoratorTable:
		st := f.Style
		if displayOf(st, "table_layout") == "fixed" {
			w, _ := st.Get("width")
			if s, ok := w.(string); !ok || s != "auto" {
				f.CellmapLayoutFixed = true
			}
		}

	case DecoratorPage:
		f.PageFull = false
		f.InTable = 0
		f.bottomPageSet = false
	}
}

// resolveImage is FrameDecorator\Image::__construct: the URL resolution of
// Image/Cache::resolve_url and the broken-image fallback that sizes the frame
// from its alt text. The resolver (Cache) is M14; without one the URL is kept
// as-is and the image is not broken.
func (t *Tree) resolveImage(frame int32) {
	f := &t.Frames[frame]
	url := getAttr(t.Doc, f.Node, "src")

	info := t.imageInfo(url)
	f.ImageURL = info.URL
	f.ImageMsg = ""
	if info.Broken {
		f.ImageMsg = "Image not found"
	}

	if info.Broken {
		if alt := getAttr(t.Doc, f.Node, "alt"); alt != "" {
			st := f.Style
			family := displayOf(st, "font_family")
			size := phpFloat(mustGet(st, "font_size"))
			wordSpacing := phpFloat(mustGet(st, "word_spacing"))
			letterSpacing := phpFloat(mustGet(st, "letter_spacing"))
			if t.Metrics != nil {
				st.SetProp("width", t.Metrics.TextWidth(alt, family, size, wordSpacing, letterSpacing), false, true)
				st.SetProp("height", t.Metrics.FontHeight(family, size), false, true)
			}
		}
	}
}

// imageInfo runs the image resolver hook (Cache::resolve_url).
func (t *Tree) imageInfo(url string) ImageInfo {
	if t.ResolveImage != nil {
		return t.ResolveImage(url)
	}
	return ImageInfo{URL: url}
}

// resample is FrameDecorator\Image::resample: pixel length to pt by DPI.
func (t *Tree) resample(length float64) float64 {
	dpi := 96.0
	if t.StyleCfg != nil && t.StyleCfg.DPI != 0 {
		dpi = t.StyleCfg.DPI
	}
	return (length * 72) / dpi
}

// BulletWidth is FrameDecorator\ListBullet::get_width.
func (t *Tree) BulletWidth(frame int32) float64 {
	f := &t.Frames[frame]
	if f.Decorator == DecoratorListBulletImage {
		return f.ImageWidth
	}
	return listBulletWidth(f.Style)
}

// BulletHeight is FrameDecorator\ListBullet::get_height.
func (t *Tree) BulletHeight(frame int32) float64 {
	f := &t.Frames[frame]
	if f.Decorator == DecoratorListBulletImage {
		return f.ImageHeight
	}
	return listBulletHeight(f.Style)
}

// listBulletWidth is ListBullet::get_width on the style (the fallback of
// ListBulletImage::__construct's parent::get_width).
func listBulletWidth(st *style.Style) float64 {
	if displayOf(st, "list_style_type") == "none" {
		return 0.0
	}
	return phpFloat(mustGet(st, "font_size")) * BulletSize
}

// listBulletHeight is ListBullet::get_height on the style.
func listBulletHeight(st *style.Style) float64 {
	if displayOf(st, "list_style_type") == "none" {
		return 0.0
	}
	return phpFloat(mustGet(st, "font_size")) * BulletSize
}

// BulletMarginWidth is FrameDecorator\ListBullet::get_margin_width.
func (t *Tree) BulletMarginWidth(frame int32) float64 {
	f := &t.Frames[frame]
	if f.Decorator == DecoratorListBulletImage {
		st := f.Style
		return f.ImageWidth + phpFloat(mustGet(st, "font_size"))*MarkerIndent
	}
	if displayOf(f.Style, "list_style_type") == "none" {
		return 0.0
	}
	return phpFloat(mustGet(f.Style, "font_size")) * (BulletSize + MarkerIndent)
}

// BulletMarginHeight is FrameDecorator\ListBullet::get_margin_height.
func (t *Tree) BulletMarginHeight(frame int32) float64 {
	f := &t.Frames[frame]
	st := f.Style
	family := displayOf(st, "font_family")
	size := phpFloat(mustGet(st, "font_size"))
	divisor := 1.0
	if size > 0 {
		divisor = size
	}
	lineHeight := phpFloat(mustGet(st, "line_height"))
	if f.Decorator == DecoratorListBulletImage {
		fontHeight := t.Metrics.FontHeight(family, size)
		baseline := t.Metrics.FontBaseline(family, size)
		factor := lineHeight / divisor
		// FIXME: Tries to approximate replacing the space above the font
		// baseline with the image (as ListBulletImage::get_margin_height)
		return factor*(fontHeight-baseline) + f.ImageHeight
	}
	if displayOf(st, "list_style_type") == "none" {
		return 0.0
	}
	fontHeight := t.Metrics.FontHeight(family, size)
	return (lineHeight / divisor) * fontHeight
}

// CreateAnonymousChild is AbstractFrameDecorator::create_anonymous_child: an
// anonymous element child frame inheriting the parent's styles. The caller
// inserts it into the tree (the table fix-up of FrameDecorator/Table::normalize
// uses it at reflow, M9/M11).
func (t *Tree) CreateAnonymousChild(parent int32, nodeName, display string) int32 {
	st := t.Frames[parent].Style
	childStyle := style.New(t.StyleCfg, int(css.OrigAuthor))
	childStyle.SetProp("display", display, false, true)
	childStyle.Inherit(st)

	node := t.Doc.NewElement(nodeName, nil)
	frame := t.newFrame(node)
	t.Frames[frame].Style = childStyle

	return t.DecorateFrame(frame, t.Frames[parent].Root)
}
