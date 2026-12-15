// The frame side of Stylesheet::apply_styles: every frame gets a style. The
// element frames take the merged style css.ApplyStyles computed for their
// element; text and other anonymous frames get a fresh style inherited from the
// nearest element parent, as apply_styles' frame loop does with create_style
// and inherit.

package frame

import (
	"github.com/onpaysb/dompdf-go/css"
	"github.com/onpaysb/dompdf-go/html"
	"github.com/onpaysb/dompdf-go/style"
)

// AssignStyles assigns the styles of the frames: the per-element styles of
// css.ApplyStyles for the element frames, and an inherited default style for
// the anonymous frames (text nodes and the like), as Stylesheet::apply_styles
// does when it walks the tree.
func (t *Tree) AssignStyles(styles map[int32]*style.Style) {
	var walk func(frame int32, parentStyle *style.Style)
	walk = func(frame int32, parentStyle *style.Style) {
		f := &t.Frames[frame]
		var st *style.Style
		if t.Doc.Nodes[f.Node].Type == html.ElementNode {
			st = styles[f.Node]
			parentStyle = st
		} else {
			// Styles can only be applied directly to DOMElements; anonymous
			// frames inherit from their parent
			st = style.New(t.StyleCfg, int(css.OrigAuthor))
			st.Inherit(parentStyle)
		}
		f.Style = st

		for child := f.FirstChild; child >= 0; child = t.Frames[child].NextSibling {
			walk(child, parentStyle)
		}
	}
	walk(t.Root, nil)
}
