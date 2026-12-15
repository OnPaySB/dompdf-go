// Package css parses stylesheets and selectors: the parsing half of
// src/Css/Stylesheet.php from dompdf 3.1.6 (_parse_css, _parse_sections,
// _parse_properties, _parse_import, _parse_font_face, selectorToXpath,
// specificity, parse_string, resolve_url and the PATTERN_* expressions), with
// the UA stylesheet lib/res/html.css parsed once per process and reused.
//
// The cascade, computed values and selector matching live in the style package
// (Css/Style.php); this package keeps declarations as parsed — ordered
// (property, raw value, important) triples, with var() and calc() values kept
// verbatim — and compiles selectors into sequences of simple-selector tests for
// the matcher, keeping the original selector text and the XPath query of
// selectorToXpath for dumps.
//
// The segment regex of _parse_css (with its PCRE conditionals, backreferences
// and (?R) recursion) is matched by an explicit backtracking engine in
// pattern.go, since Go's regexp cannot express it; the engine explores the same
// alternatives in the same order PCRE does and counts the same backtracking
// events, so its 1,000,000 attempt limit behaves like pcre.backtrack_limit.
package css
