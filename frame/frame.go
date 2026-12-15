// This file ports Frame.php: the frame itself, its tree links, ids, style and
// layout slots, and the get/set methods construction and the dumps need.
// Splitting (Frame::split) and dispose are later milestones (M9/M12).

package frame

import (
	"github.com/onpaysb/dompdf-go/html"
	"github.com/onpaysb/dompdf-go/style"
)

// WS states of Frame::$_ws_state (Frame::ws_trim, WIP code dompdf never calls).
const (
	WSText  = 1 // Frame::WS_TEXT
	WSSpace = 2 // Frame::WS_SPACE
)

// Frame is dompdf's Frame: one box of the frame tree. Decorator, positioner and
// reflower behaviour is dispatched on the three kind fields (the assignment of
// Frame/Factory.php), replacing dompdf's four objects per frame. State that
// dompdf keeps on the decorator objects (AbstractFrameDecorator and subclasses)
// lives here too, grouped by the class it ports.
type Frame struct {
	// _node: the DOMElement or DOMText this frame represents.
	Node int32
	// _id: unique identifier, also stored as the node's frame_id attribute.
	ID int32

	// _style: the calculated style.
	Style *style.Style

	// The tree links, as the _parent/_first_child/_last_child/_prev_sibling/
	// _next_sibling indexes of neighbouring frames (-1 for none).
	Parent      int32
	FirstChild  int32
	LastChild   int32
	PrevSibling int32
	NextSibling int32

	// The decoration: which FrameDecorator, Positioner and FrameReflower class
	// Factory assigned (the short class names, e.g. DecoratorBlock).
	Decorator  Decorator
	Positioner Positioner
	Reflower   Reflower

	// _root: the root frame (AbstractFrameDecorator::set_root).
	Root int32

	// _containing_block and _position: the layout slots of Frame.php. The set
	// flags stand for the PHP null values.
	containingBlock [4]float64
	containingSet   [4]bool
	position        [2]float64
	positionSet     [2]bool

	// _opacity: absolute opacity of this frame.
	Opacity float64

	// _containing_line: the containing LineBox (M9).
	ContainingLine int32

	// _already_pushed, _float_next_line and the split flags of
	// AbstractFrameDecorator (M9/M12).
	AlreadyPushed bool
	FloatNextLine bool
	IsSplit       bool
	IsSplitOff    bool

	// AbstractFrameDecorator state: _counters and content_set.
	Counters   map[string]int
	ContentSet bool

	// FrameDecorator\Text state.
	TextSpacing float64
	MappedFont  string
	TrailingWs  string

	// FrameDecorator\Image state (the URL resolution itself is Image/Cache.php,
	// M14). ImageWidth/ImageHeight are ListBulletImage's resampled dimensions.
	ImageURL    string
	ImageMsg    string
	ImageWidth  float64
	ImageHeight float64

	// FrameDecorator\Table state; the cellmap itself is M11.
	CellmapLayoutFixed bool

	// FrameDecorator\TableCell state.
	ContentHeight float64

	// FrameDecorator\Page state.
	PageFull       bool
	InTable        int
	BottomPageEdge float64
	bottomPageSet  bool

	// FrameDecorator\Block state; the line boxes and dangling markers are M9.
	CurrentLine int

	// _is_cache of Frame: memoised is_* results (0 = not computed).
	cacheText       int8
	cachePositioned int8
	cacheAbsolute   int8
	cacheBlock      int8
	cacheBlockLvl   int8
	cacheInlineLvl  int8
	cacheInFlow     int8
	cachePre        int8
	cacheTable      int8

	owner *Tree
}

// newFrame initialises a frame as Frame::__construct does, without the id.
func newFrame(owner *Tree, node int32) *Frame {
	return &Frame{
		owner:           owner,
		Node:            node,
		Parent:          -1,
		FirstChild:      -1,
		LastChild:       -1,
		PrevSibling:     -1,
		NextSibling:     -1,
		Root:            -1,
		ContainingLine:  -1,
		Opacity:         1.0,
		cachePositioned: 0,
	}
}

// GetNode is Frame::get_node.
func (f *Frame) GetNode() int32 { return f.Node }

// GetId is Frame::get_id.
func (f *Frame) GetId() int32 { return f.ID }

// GetStyle is Frame::get_style.
func (f *Frame) GetStyle() *style.Style { return f.Style }

// SetStyle is Frame::set_style.
func (f *Frame) SetStyle(s *style.Style) { f.Style = s }

// GetDecorator is Frame::get_decorator: the kind assigned by Factory.
func (f *Frame) GetDecorator() Decorator { return f.Decorator }

// GetPositioner is Frame::get_positioner (NullPositioner if none was set).
func (f *Frame) GetPositioner() Positioner { return f.Positioner }

// GetReflower is Frame::get_reflower (ReflowerNone if none was set).
func (f *Frame) GetReflower() Reflower { return f.Reflower }

// GetContainingBlock is Frame::get_containing_block; ok is false where PHP has
// null. The keys are 0=x, 1=y, 2=w, 3=h.
func (f *Frame) GetContainingBlock(i int) (float64, bool) {
	return f.containingBlock[i], f.containingSet[i]
}

// SetContainingBlock is Frame::set_containing_block: only numeric values are
// stored (the is_numeric checks).
func (f *Frame) SetContainingBlock(x, y, w, h *float64) {
	if x != nil {
		f.containingBlock[0], f.containingSet[0] = *x, true
	}
	if y != nil {
		f.containingBlock[1], f.containingSet[1] = *y, true
	}
	if w != nil {
		f.containingBlock[2], f.containingSet[2] = *w, true
	}
	if h != nil {
		f.containingBlock[3], f.containingSet[3] = *h, true
	}
}

// GetPosition is Frame::get_position; ok is false where PHP has null. The keys
// are 0=x, 1=y.
func (f *Frame) GetPosition(i int) (float64, bool) {
	return f.position[i], f.positionSet[i]
}

// SetPosition is Frame::set_position: only numeric values are stored.
func (f *Frame) SetPosition(x, y *float64) {
	if x != nil {
		f.position[0], f.positionSet[0] = *x, true
	}
	if y != nil {
		f.position[1], f.positionSet[1] = *y, true
	}
}

// GetOpacity is Frame::get_opacity; a non-nil opacity sets it first.
func (f *Frame) GetOpacity(opacity *float64) float64 {
	if opacity != nil {
		f.SetOpacity(*opacity)
	}
	return f.Opacity
}

// SetOpacity is Frame::set_opacity: the opacity is relative to the parent.
func (f *Frame) SetOpacity(opacity float64) {
	base := 1.0
	if f.Parent >= 0 {
		base = f.owner.Frames[f.Parent].Opacity
	}
	f.Opacity = base * opacity
}

// IsTextNode is Frame::is_text_node.
func (f *Frame) IsTextNode() bool {
	if f.cacheText == 0 {
		f.cacheText = boolCache(f.owner.Doc.Nodes[f.Node].Type == html.TextNode)
	}
	return f.cacheText == 1
}

// IsPositioned is Frame::is_positioned (Style::POSITIONED_TYPES).
func (f *Frame) IsPositioned() bool {
	if f.cachePositioned == 0 {
		pos := displayOf(f.Style, "position")
		f.cachePositioned = boolCache(containsStr(style.PositionedTypes, pos))
	}
	return f.cachePositioned == 1
}

// IsAbsolute is Frame::is_absolute.
func (f *Frame) IsAbsolute() bool {
	if f.cacheAbsolute == 0 {
		f.cacheAbsolute = boolCache(f.Style.IsAbsolute())
	}
	return f.cacheAbsolute == 1
}

// IsBlock is Frame::is_block (a block container, Style::BLOCK_TYPES).
func (f *Frame) IsBlock() bool {
	if f.cacheBlock == 0 {
		f.cacheBlock = boolCache(containsStr(style.BlockTypes, displayOf(f.Style, "display")))
	}
	return f.cacheBlock == 1
}

// IsBlockLevel is Frame::is_block_level.
func (f *Frame) IsBlockLevel() bool {
	if f.cacheBlockLvl == 0 {
		f.cacheBlockLvl = boolCache(containsStr(style.BlockLevelTypes, displayOf(f.Style, "display")))
	}
	return f.cacheBlockLvl == 1
}

// IsInlineLevel is Frame::is_inline_level.
func (f *Frame) IsInlineLevel() bool {
	if f.cacheInlineLvl == 0 {
		f.cacheInlineLvl = boolCache(containsStr(style.InlineLevelTypes, displayOf(f.Style, "display")))
	}
	return f.cacheInlineLvl == 1
}

// IsInFlow is Frame::is_in_flow.
func (f *Frame) IsInFlow() bool {
	if f.cacheInFlow == 0 {
		f.cacheInFlow = boolCache(f.Style.IsInFlow())
	}
	return f.cacheInFlow == 1
}

// IsPre is Frame::is_pre (white-space: pre or pre-wrap).
func (f *Frame) IsPre() bool {
	if f.cachePre == 0 {
		ws := displayOf(f.Style, "white_space")
		f.cachePre = boolCache(ws == "pre" || ws == "pre-wrap")
	}
	return f.cachePre == 1
}

// IsTable is Frame::is_table (Style::TABLE_TYPES).
func (f *Frame) IsTable() bool {
	if f.cacheTable == 0 {
		f.cacheTable = boolCache(containsStr(style.TableTypes, displayOf(f.Style, "display")))
	}
	return f.cacheTable == 1
}

// IsAutoHeight is Frame::is_auto_height: strict "auto" among the height-related
// values, containing block height included.
func (f *Frame) IsAutoHeight() bool {
	s := f.Style
	return strictAuto(
		mustGet(s, "height"), mustGet(s, "margin_top"), mustGet(s, "margin_bottom"),
		mustGet(s, "border_top_width"), mustGet(s, "border_bottom_width"),
		mustGet(s, "padding_top"), mustGet(s, "padding_bottom"),
		f.containingValue(3),
	)
}

// IsAutoWidth is Frame::is_auto_width.
func (f *Frame) IsAutoWidth() bool {
	s := f.Style
	return strictAuto(
		mustGet(s, "width"), mustGet(s, "margin_left"), mustGet(s, "margin_right"),
		mustGet(s, "border_left_width"), mustGet(s, "border_right_width"),
		mustGet(s, "padding_left"), mustGet(s, "padding_right"),
		f.containingValue(2),
	)
}

// containingValue returns the containing block value, nil when unset (PHP null).
func (f *Frame) containingValue(i int) any {
	if !f.containingSet[i] {
		return nil
	}
	return f.containingBlock[i]
}

// GetMarginWidth is Frame::get_margin_width: the margin box width in pt. The
// (float) cast maps "auto"/"none" to 0 like PHP's does.
func (f *Frame) GetMarginWidth() float64 {
	s := f.Style
	cbW := f.cbRef(2)
	return phpFloat(s.LengthInPt([]any{
		mustGet(s, "width"), mustGet(s, "margin_left"), mustGet(s, "margin_right"),
		mustGet(s, "border_left_width"), mustGet(s, "border_right_width"),
		mustGet(s, "padding_left"), mustGet(s, "padding_right"),
	}, cbW))
}

// GetMarginHeight is Frame::get_margin_height: the margin box height in pt.
func (f *Frame) GetMarginHeight() float64 {
	s := f.Style
	cbW := f.cbRef(2)
	cbH := f.cbRef(3)
	return phpFloat(s.LengthInPt([]any{
		mustGet(s, "height"),
		phpFloat(s.LengthInPt([]any{
			mustGet(s, "border_top_width"), mustGet(s, "border_bottom_width"),
			mustGet(s, "margin_top"), mustGet(s, "margin_bottom"),
			mustGet(s, "padding_top"), mustGet(s, "padding_bottom"),
		}, cbW)),
	}, cbH))
}

// GetContentBox is Frame::get_content_box (x, y, w, h).
func (f *Frame) GetContentBox() [4]float64 {
	s := f.Style
	cbW := f.cbRef(2)
	cbH := f.cbRef(3)
	x, _ := f.GetPosition(0)
	y, _ := f.GetPosition(1)
	x += phpFloat(s.LengthInPt([]any{
		mustGet(s, "margin_left"), mustGet(s, "border_left_width"), mustGet(s, "padding_left"),
	}, cbW))
	y += phpFloat(s.LengthInPt([]any{
		mustGet(s, "margin_top"), mustGet(s, "border_top_width"), mustGet(s, "padding_top"),
	}, cbW))
	w := phpFloat(s.LengthInPt(mustGet(s, "width"), cbW))
	h := phpFloat(s.LengthInPt(mustGet(s, "height"), cbH))
	return [4]float64{x, y, w, h}
}

// GetPaddingBox is Frame::get_padding_box (x, y, w, h).
func (f *Frame) GetPaddingBox() [4]float64 {
	s := f.Style
	cbW := f.cbRef(2)
	cbH := f.cbRef(3)
	x, _ := f.GetPosition(0)
	y, _ := f.GetPosition(1)
	x += phpFloat(s.LengthInPt([]any{
		mustGet(s, "margin_left"), mustGet(s, "border_left_width"),
	}, cbW))
	y += phpFloat(s.LengthInPt([]any{
		mustGet(s, "margin_top"), mustGet(s, "border_top_width"),
	}, cbW))
	w := phpFloat(s.LengthInPt([]any{
		mustGet(s, "padding_left"), mustGet(s, "width"), mustGet(s, "padding_right"),
	}, cbW))
	h := phpFloat(s.LengthInPt([]any{
		mustGet(s, "padding_top"), mustGet(s, "padding_bottom"),
		phpFloat(s.LengthInPt(mustGet(s, "height"), cbH)),
	}, cbW))
	return [4]float64{x, y, w, h}
}

// GetBorderBox is Frame::get_border_box (x, y, w, h).
func (f *Frame) GetBorderBox() [4]float64 {
	s := f.Style
	cbW := f.cbRef(2)
	cbH := f.cbRef(3)
	x, _ := f.GetPosition(0)
	y, _ := f.GetPosition(1)
	x += phpFloat(s.LengthInPt(mustGet(s, "margin_left"), cbW))
	y += phpFloat(s.LengthInPt(mustGet(s, "margin_top"), cbW))
	w := phpFloat(s.LengthInPt([]any{
		mustGet(s, "border_left_width"), mustGet(s, "padding_left"),
		mustGet(s, "width"), mustGet(s, "padding_right"),
		mustGet(s, "border_right_width"),
	}, cbW))
	h := phpFloat(s.LengthInPt([]any{
		mustGet(s, "border_top_width"), mustGet(s, "padding_top"),
		mustGet(s, "padding_bottom"), mustGet(s, "border_bottom_width"),
		phpFloat(s.LengthInPt(mustGet(s, "height"), cbH)),
	}, cbW))
	return [4]float64{x, y, w, h}
}

// Reset is Frame::reset: clear the layout slots and the style's used values.
// (AbstractFrameDecorator::reset recurses into the children; M9/M12 call it.)
func (f *Frame) Reset() {
	f.containingSet = [4]bool{}
	f.positionSet = [2]bool{}
	f.Style.Reset()
}

// displayOf reads a computed string property.
func displayOf(s *style.Style, prop string) string {
	v, _ := s.Get(prop)
	str, _ := v.(string)
	return str
}

// mustGet reads a computed value for the length lists of Frame.php.
func mustGet(s *style.Style, prop string) any {
	v, _ := s.Get(prop)
	return v
}

// strictAuto is in_array("auto", [...], true).
func strictAuto(vals ...any) bool {
	for _, v := range vals {
		if s, ok := v.(string); ok && s == "auto" {
			return true
		}
	}
	return false
}

// phpFloat is PHP's (float) cast of a length_in_pt result: numbers pass
// through, "auto"/"none" and anything else become 0.
func phpFloat(v any) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case int:
		return float64(x)
	}
	return 0.0
}

// boolCache maps a bool to the 1/-1 cache encoding.
func boolCache(b bool) int8 {
	if b {
		return 1
	}
	return -1
}

func containsStr(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// cbRef is a containing block value as a length_in_pt reference size: nil
// where PHP has null (percentages then resolve against the font size).
func (f *Frame) cbRef(i int) *float64 {
	if !f.containingSet[i] {
		return nil
	}
	v := f.containingBlock[i]
	return &v
}
