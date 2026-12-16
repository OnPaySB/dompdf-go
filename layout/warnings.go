// The Helpers::record_warnings messages of Cellmap.php, recorded on the
// context's shared $_dompdf_warnings sink (Context.Warnings).

package layout

// warn records a Helpers::record_warnings message.
func (c *Context) warn(msg string) {
	if c.Warnings != nil {
		*c.Warnings = append(*c.Warnings, msg)
	}
}
