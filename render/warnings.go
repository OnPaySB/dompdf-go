// The Helpers::record_warnings messages of Renderer/AbstractRenderer.php,
// recorded on the renderer's shared $_dompdf_warnings sink (Options.Warnings).

package render

import (
	"math"
	"strconv"
)

// warn records a Helpers::record_warnings message.
func (r *Renderer) warn(msg string) {
	if r.opts.Warnings != nil {
		*r.opts.Warnings = append(*r.opts.Warnings, msg)
	}
}

// mbString is the "calculated size: X MB" number: round($bytes / 1048576, 2)
// as PHP stringifies the float (precision 14).
func mbString(bytes float64) string {
	x := math.Round(bytes/1048576*100) / 100
	return strconv.FormatFloat(x, 'G', 14, 64)
}
