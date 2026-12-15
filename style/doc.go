// Package style holds CSS property values and the cascade: it ports the
// property system of dompdf's Css/Style.php — the property table and defaults,
// the _set_* shorthand setters, the _compute_* computed-value functions, the
// _get_* used-value getters, __get's lazy value flow, and merge() and
// inherit() with the inherit/initial/unset handling.
//
// It ports src/Css/Style.php, src/Css/Color.php, src/Css/Content.php
// (src/Css/Content/*.php) and src/Css/AttributeTranslator.php from dompdf
// 3.1.6, plus the pieces of src/Css/Stylesheet.php and src/Helpers.php that
// Style calls: parse_string and resolve_url (with build_url, explode_url and
// parse_url) live here because the css package's API is not this package's
// concern.
//
// Values follow PHP's model: property values are strings with lazy computation
// through the same value flow as $style->_props and __get (specified,
// computed, used), not a typed-slot layout. Keep the PHP names recognisable:
// SetProp is set_prop, GetSpecified is get_specified, Set is __set, SetUsed is
// set_used, Get is __get, and the set/compute/get dispatch tables hold the
// _set_*/_compute_*/_get_* ports keyed by property name.
package style
