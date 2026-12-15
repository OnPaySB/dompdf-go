// Package layout reflows frames into boxes on pages.
//
// It ports src/FrameReflower/AbstractFrameReflower.php (the shared helpers),
// src/FrameReflower/Block.php, Inline.php, Text.php, Image.php,
// ListBullet.php and Page.php (the driver), src/LineBox.php, the
// src/Positioner/*.php positioners, the reflow-time operations of
// src/FrameDecorator/AbstractFrameDecorator.php (copy, deep_copy, split,
// reset and the counters) and Block.php and Text.php's decorator state, and
// src/FrameDecorator/Table.php's normalize fix-up (table layout itself is
// M11).
package layout
