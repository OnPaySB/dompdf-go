// The Helpers::record_warnings messages of Stylesheet.php: the stylesheet
// records them on the shared $_dompdf_warnings sink of the document
// (Config.Warnings), in the order PHP records them.

package css

import "github.com/onpaysb/dompdf-go/style"

// warn records a Helpers::record_warnings message.
func (s *Stylesheet) warn(msg string) {
	if s.cfg.Warnings != nil {
		*s.cfg.Warnings = append(*s.cfg.Warnings, msg)
	}
}

// warnUnknownProps records the "is not a recognized CSS property" messages of
// Style::set_prop for one parsed declaration block, as _parse_properties does
// when it builds the shared Style object of a ruleset (at parse time, in
// declaration order). The apply-time re-parse of the same declarations is
// silent (style.Config.Silent).
func (s *Stylesheet) warnUnknownProps(decls []Declaration) {
	if s.cfg.Warnings == nil {
		return
	}
	probe := style.New(&style.Config{Warnings: s.cfg.Warnings}, 0)
	for _, d := range decls {
		probe.SetProp(d.Property, d.Value, d.Important, false)
	}
}

// silentConfig is the config the stylesheet's apply-time re-parses use: the
// property warnings of these declarations were already recorded at parse time.
func silentConfig(scfg *style.Config) *style.Config {
	cfg := *scfg
	cfg.Silent = true
	return &cfg
}
