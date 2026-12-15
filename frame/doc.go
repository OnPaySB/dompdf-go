// Package frame ports dompdf's frame tree: Frame.php (the frame), Frame/FrameTree.php
// (tree construction), Frame/Factory.php (decoration), FrameDecorator/*.php (the
// decorators' construction-time work) and FrameReflower/Text's pre_process_text.
// prep.go is build_tree's DOM pass; styles.go applies the styles to the frames;
// dump.go renders reference/frames.php's dump format.
package frame
