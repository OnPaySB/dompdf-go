// Package svg draws SVG images on the PDF with github.com/boxesandglue/svgreader, which turns an SVG into the
// operators of a content stream. It takes the place of the SVG library dompdf uses and isn't a port of it, so
// the two draw some images differently.
//
// size.go gives the size of an image. clean.go reads a file and rewrites it for svgreader: within limits,
// without the input svgreader can't cope with, and with the <use> references, nested viewports and gradient
// references it doesn't know resolved. draw.go supplies what its output needs from the PDF: fonts, graphics
// states, gradients and groups.
package svg
