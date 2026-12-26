package style

import (
	"errors"
	"strings"
	"sync"
)

// FontMetrics is the font lookup surface Style::_get_font_family uses
// (FontMetrics::getType and FontMetrics::getFont).
type FontMetrics interface {
	Type(typ string) string
	Font(familyRaw *string, subtypeRaw string) *string
}

// ProtocolRule is one rule of Options::getAllowedProtocols: it validates a
// resolved URL.
type ProtocolRule func(uri string) (bool, string)

// MediaQuery is one media query triple of Style's media queries
// (feature, value, operator). Value is nil for a conditionless query.
type MediaQuery struct {
	Feature  string
	Value    *string
	Operator string
}

// MediaQueries is the media query grouping of a style (logic-or of groups).
type MediaQueries [][]MediaQuery

// Config is the environment a Style resolves values against: the parts of
// Stylesheet, Dompdf and Options that Css/Style.php reads.
type Config struct {
	DPI         float64
	DefaultFont string
	FontMetrics FontMetrics
	// RootStyle returns the tree root's style for `rem` units (Dompdf's
	// getTree()->get_root()->get_style()), or nil without a tree.
	RootStyle func() *Style

	PaperSizes map[string][4]float64
	PaperSize  [4]float64

	// URL resolution context of the stylesheet (Stylesheet::resolve_url).
	Protocol         string
	Host             string
	BasePath         string
	Chroot           []string
	AllowedProtocols map[string][]ProtocolRule
	Blobs            map[string]string

	// Warnings collects $_dompdf_warnings messages when non-nil.
	Warnings *[]string

	// Silent suppresses SetProp's "is not a recognized CSS property" warnings:
	// the stylesheet records those when the declaration is parsed (as PHP does
	// in _parse_properties), so its apply-time re-parse stays quiet.
	Silent bool

	// lengths is the static cache of Style::single_length_in_pt, kept per
	// document: a rem length also depends on the root font size, which is not
	// part of the key.
	lengths map[lengthKey]*float64
}

// lengthKey is a length declaration and what it is resolved against.
type lengthKey struct {
	l                  string
	dpi, ref, fontSize float64
}

// Silenced returns a copy of the config with Silent set. The copy shares the
// length cache.
func (c *Config) Silenced() *Config {
	c.initLengths()
	cfg := *c
	cfg.Silent = true
	return &cfg
}

func (c *Config) initLengths() {
	if c.lengths == nil {
		c.lengths = map[lengthKey]*float64{}
	}
}

func (c *Config) warn(msg string) {
	if c.Warnings != nil {
		*c.Warnings = append(*c.Warnings, msg)
	}
}

// Warn records a Helpers::record_warnings message on the config's sink, as
// record_warnings appends to the global $_dompdf_warnings. Unlike the internal
// warn it is not affected by Silent.
func (c *Config) Warn(msg string) {
	if c.Warnings != nil {
		*c.Warnings = append(*c.Warnings, msg)
	}
}

// Defaults of the first Config used (Style::$_defaults is static in PHP).
var (
	defaultsOnce  sync.Once
	defaultsVals  map[string]Value
	defaultsByID  []Value // parallel to defaultsTable
	defaultsOrder []string
)

func initDefaults(defaultFont string) {
	defaultsOnce.Do(func() {
		defaultsVals = make(map[string]Value, len(defaultsTable))
		defaultsByID = make([]Value, len(defaultsTable))
		for i, e := range defaultsTable {
			v := e.val
			if e.prop == "font_family" {
				v = defaultFont
			}
			defaultsVals[e.prop] = v
			defaultsByID[i] = v
			defaultsOrder = append(defaultsOrder, e.prop)
		}
		pidx = buildPropIndex()
	})
}

// maybeVal distinguishes an absent map entry from a nil value, as PHP's
// array_key_exists does.
type maybeVal struct {
	v  Value
	ok bool
}

// Fixed property IDs of the hot internal paths, resolved once at init.
var (
	idFontSize, idFontFamily, idPosition, idFloat       propID
	idWordBreak, idOverflowWrap                         propID
	idMarginBottom, idPaddingBottom                     propID
	idBorderBottomWidth, idBorderBottomStyle            propID
	idBorderTopLeftRadius, idBorderTopRightRadius       propID
	idBorderBottomLeftRadius, idBorderBottomRightRadius propID
	sideWidthIDs, sideStyleIDs, sideColorIDs            [4]propID
)

func init() {
	idFontSize = mustPropID("font_size")
	idFontFamily = mustPropID("font_family")
	idPosition = mustPropID("position")
	idFloat = mustPropID("float")
	idWordBreak = mustPropID("word_break")
	idOverflowWrap = mustPropID("overflow_wrap")
	idMarginBottom = mustPropID("margin_bottom")
	idPaddingBottom = mustPropID("padding_bottom")
	idBorderBottomWidth = mustPropID("border_bottom_width")
	idBorderBottomStyle = mustPropID("border_bottom_style")
	idBorderTopLeftRadius = mustPropID("border_top_left_radius")
	idBorderTopRightRadius = mustPropID("border_top_right_radius")
	idBorderBottomLeftRadius = mustPropID("border_bottom_left_radius")
	idBorderBottomRightRadius = mustPropID("border_bottom_right_radius")
	for i, side := range []string{"top", "right", "bottom", "left"} {
		sideWidthIDs[i] = mustPropID("border_" + side + "_width")
		sideStyleIDs[i] = mustPropID("border_" + side + "_style")
		sideColorIDs[i] = mustPropID("border_" + side + "_color")
	}
}

// containsID reports whether a propID list holds an ID.
func containsID(list []propID, id propID) bool {
	for _, v := range list {
		if v == id {
			return true
		}
	}
	return false
}

// Style is Dompdf\Css\Style: a set of CSS properties with PHP's string-first
// value flow (specified, computed and used values resolved lazily). The
// property maps are propMap: interned IDs in insertion order.
type Style struct {
	cfg    *Config
	origin int

	mediaQueries MediaQueries

	importantProps   propMap // presence-only
	props            propMap // _props
	propsSpecified   propMap // presence-only
	propsComputed    propMap
	propsUsed        propMap
	nonFinalUsed     propMap // presence-only
	propStack        []propID
	varStack         []string
	parentStyle      *Style
	frame            any
	computedBottom   maybeVal
	hasBorderRadius  *bool
	resolvedBorderRb *[4]float64
}

// New creates a Style as `new Style($stylesheet, $origin)` does, with the
// defaults initialised from the config (once per process, as in PHP).
func New(cfg *Config, origin int) *Style {
	initDefaults(cfg.DefaultFont)
	cfg.initLengths()
	// The maps allocate on first write; a fresh Style is one allocation.
	s := &Style{
		cfg:            cfg,
		origin:         origin,
		importantProps: propMap{presenceOnly: true},
		propsSpecified: propMap{presenceOnly: true},
		nonFinalUsed:   propMap{presenceOnly: true},
	}
	return s
}

// setComputed records a computed value.
func (s *Style) setComputed(prop propID, v Value) {
	s.propsComputed.set(prop, v)
}

// setUsed records a used value.
func (s *Style) setUsed(prop propID, v Value) {
	s.propsUsed.set(prop, v)
}

// setNonFinal marks a used value as non-final.
func (s *Style) setNonFinal(prop propID) {
	s.nonFinalUsed.set(prop, true)
}

// DefaultsOrder lists the property names of the defaults table in PHP order.
func DefaultsOrder() []string {
	initDefaults("")
	return append([]string{}, defaultsOrder...)
}

// PropKeys lists the properties set on the style in _props order.
func (s *Style) PropKeys() []string {
	names := make([]string, len(s.props.e))
	for i, ent := range s.props.e {
		names[i] = propName(ent.id)
	}
	return names
}

// PropsSpecified lists the properties set directly (or via shorthand) in
// _props_specified order.
func (s *Style) PropsSpecified() []string {
	names := make([]string, len(s.propsSpecified.e))
	for i, ent := range s.propsSpecified.e {
		names[i] = propName(ent.id)
	}
	return names
}

// ImportantProps lists the properties set via !important declarations in
// _important_props order.
func (s *Style) ImportantProps() []string {
	names := make([]string, len(s.importantProps.e))
	for i, ent := range s.importantProps.e {
		names[i] = propName(ent.id)
	}
	return names
}

// Config returns the environment of the style.
func (s *Style) Config() *Config { return s.cfg }

// IsCustomProperty is Style::is_custom_property.
func IsCustomProperty(prop string) bool {
	return strings.HasPrefix(prop, "--")
}

// IsCustomProperty is Style::is_custom_property.
func (s *Style) IsCustomProperty(prop string) bool { return IsCustomProperty(prop) }

// IsAbsolute is Style::is_absolute.
func (s *Style) IsAbsolute() bool {
	position := s.mustGetID(idPosition)
	return position == "absolute" || position == "fixed"
}

// IsInFlow is Style::is_in_flow.
func (s *Style) IsInFlow() bool {
	f := s.mustGetID(idFloat)
	return f == "none" && !s.IsAbsolute()
}

// SetMediaQueries is Style::set_media_queries.
func (s *Style) SetMediaQueries(m MediaQueries) { s.mediaQueries = m }

// GetMediaQueries is Style::get_media_queries.
func (s *Style) GetMediaQueries() MediaQueries { return s.mediaQueries }

// SetFrame is Style::set_frame.
func (s *Style) SetFrame(f any) { s.frame = f }

// GetFrame is Style::get_frame.
func (s *Style) GetFrame() any { return s.frame }

// SetOrigin is Style::set_origin.
func (s *Style) SetOrigin(origin int) { s.origin = origin }

// GetOrigin is Style::get_origin.
func (s *Style) GetOrigin() int { return s.origin }

// Clone is PHP's `clone $style`: a copy of the property arrays (PHP arrays
// have value semantics), sharing the stylesheet, config and parent style.
func (s *Style) Clone() *Style {
	c := *s
	c.mediaQueries = append(MediaQueries(nil), s.mediaQueries...)
	for i := range c.mediaQueries {
		c.mediaQueries[i] = append([]MediaQuery(nil), s.mediaQueries[i]...)
	}
	c.importantProps = s.importantProps.clone()
	c.props = s.props.clone()
	c.propsSpecified = s.propsSpecified.clone()
	c.propsComputed = s.propsComputed.clone()
	c.propsUsed = s.propsUsed.clone()
	c.nonFinalUsed = s.nonFinalUsed.clone()
	c.propStack = append([]propID(nil), s.propStack...)
	c.varStack = append([]string(nil), s.varStack...)
	if s.hasBorderRadius != nil {
		v := *s.hasBorderRadius
		c.hasBorderRadius = &v
	}
	if s.resolvedBorderRb != nil {
		v := *s.resolvedBorderRb
		c.resolvedBorderRb = &v
	}
	return &c
}

// Reset is Style::reset: clear all non-final used values.
func (s *Style) Reset() {
	if len(s.nonFinalUsed.e) == 0 {
		return
	}
	for _, ent := range s.nonFinalUsed.e {
		s.propsUsed.del(ent.id)
	}
	s.nonFinalUsed = propMap{presenceOnly: true}
}

// ClearImportant is Style::clear_important.
func (s *Style) ClearImportant() {
	s.importantProps = propMap{presenceOnly: true}
}

// ClearCache is Style::clear_cache.
func (s *Style) ClearCache(prop string) {
	id, ok := resolveProp(prop)
	if !ok {
		return
	}
	s.clearCache(id)
}

// clearCache is Style::clear_cache for an interned property.
func (s *Style) clearCache(prop propID) {
	if prop == idBorderTopLeftRadius || prop == idBorderTopRightRadius ||
		prop == idBorderBottomLeftRadius || prop == idBorderBottomRightRadius {
		s.hasBorderRadius = nil
		s.resolvedBorderRb = nil
	}
	if prop == idMarginBottom || prop == idPaddingBottom ||
		prop == idBorderBottomWidth || prop == idBorderBottomStyle {
		s.computedBottom = maybeVal{}
	}
}

// SetProp is Style::set_prop: set a property from a value declaration.
func (s *Style) SetProp(prop string, val Value, important, clearDependencies bool) {
	// Skip some checks for CSS custom properties.
	if IsCustomProperty(prop) {
		s.setProp(internCustom(prop), val, important, clearDependencies)
		return
	}
	prop = strings.ReplaceAll(prop, "-", "_")
	id, ok := nameToID[prop]
	if !ok {
		if !s.cfg.Silent {
			s.cfg.warn("'" + prop + "' is not a recognized CSS property.")
		}
		return
	}
	s.setProp(id, val, important, clearDependencies)
}

// setProp is SetProp for an interned property.
func (s *Style) setProp(id propID, val Value, important, clearDependencies bool) {
	s.propsSpecified.set(id, true)

	// Trim declarations unconditionally, but only lower-case for comparison
	// with the general keywords.
	if str, ok := val.(string); ok {
		str = trimPHP(str)
		lower := strings.ToLower(str)
		if lower == "initial" || lower == "inherit" || lower == "unset" {
			str = lower
		}
		val = str
	}

	if subs := shorthandOf(id); subs != nil {
		// Shorthand properties directly set their respective sub-properties
		if val == "initial" || val == "inherit" || val == "unset" {
			for _, subProp := range subs {
				s.setProp(subProp, val, important, clearDependencies)
			}
		} else {
			// Resolve the CSS custom property value(s).
			str := phpStringify(val)
			// Always set the specified value for properties that use CSS
			// variables so that an invalid initial value does not prevent
			// re-computation later.
			s.props.set(id, val)

			matches := matchAllCSSVar(str)
			for _, m := range matches {
				if s.parseVar(m) == nil {
					// unset specified as for specific prop under expectation
					// it will be overridden
					for _, subProp := range subs {
						s.propsSpecified.del(subProp)
					}
					return
				}
			}
			val = replaceAllCSSVar(str, s)

			if setter := setterOf(id); setter != nil {
				values := setter(s, phpStringify(val))
				if len(values) == 0 {
					return
				}
				// Each missing sub-property is assigned its initial value
				for _, subProp := range subs {
					subVal, ok := values[propName(subProp)]
					if !ok || subVal == nil {
						subVal = defaultsFor(subProp)
					}
					s.setProp(subProp, subVal, important, clearDependencies)
					s.propsSpecified.del(subProp)
				}
			}
		}
	} else {
		// Legacy support for `word-break: break-word`
		if id == idWordBreak {
			if str, ok := val.(string); ok && strings.EqualFold(str, "break-word") {
				val = "normal"
				s.setProp(idOverflowWrap, "anywhere", important, clearDependencies)
			}
		}

		// `!important` declarations take precedence over normal ones
		if !important && s.importantProps.isset(id) {
			return
		}
		if important {
			s.importantProps.set(id, true)
		}

		// https://www.w3.org/TR/css-cascade-3/#inherit-initial
		if val == "unset" {
			if inheritedByID(id) || isCustom(id) {
				val = "inherit"
			} else {
				val = "initial"
			}
		}

		// https://www.w3.org/TR/css-cascade-3/#valdef-all-initial
		if val == "initial" && !isCustom(id) {
			val = defaultsFor(id)
		}

		// Always set the specified value for properties that use CSS
		// variables so that an invalid initial value does not prevent
		// re-computation later.
		if str, ok := val.(string); ok && matchCSSVar(str) {
			s.props.set(id, val)
		}

		computed := s.computeProp(id, val)

		// Skip invalid declarations
		if computed == nil {
			return
		}

		s.props.set(id, val)
		s.setComputed(id, computed)
		s.propsUsed.del(id)

		// TODO: this should be a directed dependency map
		if isCustom(id) && !containsID(s.propStack, id) {
			s.propStack = append(s.propStack, id)
			customName := propName(id)
			type specProp struct {
				id   propID
				name string
				val  Value
			}
			specifiedProps := []specProp{}
			for _, ent := range s.props.e {
				if s.propsSpecified.isset(ent.id) {
					specifiedProps = append(specifiedProps, specProp{ent.id, propName(ent.id), ent.v})
				}
			}
			for _, sp := range specifiedProps {
				specifiedProp, specifiedValue := sp.id, sp.val
				usesVar := false
				if isCustom(specifiedProp) {
					if str, ok := specifiedValue.(string); ok {
						usesVar = strings.Contains(str, "var("+customName)
					}
				}
				if !isCustom(specifiedProp) || usesVar {
					s.setProp(specifiedProp, specifiedValue, s.importantProps.isset(specifiedProp), true)
					if subs := shorthandOf(specifiedProp); subs != nil {
						for _, subProp := range subs {
							for _, sp2 := range specifiedProps {
								if sp2.id == subProp {
									s.setProp(subProp, sp2.val, s.importantProps.isset(subProp), true)
									break
								}
							}
						}
					}
				}
			}
			s.propStack = s.propStack[:len(s.propStack)-1]
		}

		if clearDependencies {
			// Clear the computed values of any dependent properties, so they
			// can be re-computed
			for _, dependent := range dependencyOf(id) {
				s.propsComputed.del(dependent)
				s.propsUsed.del(dependent)
			}
			s.clearCache(id)
		}
	}
}

// GetSpecified is Style::get_specified.
func (s *Style) GetSpecified(prop string) (Value, error) {
	id, ok := resolveProp(prop)
	if !ok {
		return nil, errors.New("'" + prop + "' is not a recognized CSS property.")
	}
	return s.getSpecified(id), nil
}

// getSpecified is GetSpecified for an interned property.
func (s *Style) getSpecified(id propID) Value {
	if s.props.isset(id) {
		return s.props.get(id)
	}
	return defaultsFor(id)
}

// Set is Style::__set: set a property to its final value.
func (s *Style) Set(prop string, val Value) error {
	id, ok := resolveProp(prop)
	if !ok {
		return errors.New("'" + prop + "' is not a recognized CSS property.")
	}
	return s.set(id, val)
}

// set is Set for an interned property.
func (s *Style) set(id propID, val Value) error {
	if subs := shorthandOf(id); subs != nil {
		for _, subProp := range subs {
			if err := s.set(subProp, val); err != nil {
				return err
			}
		}
		return nil
	}
	s.props.set(id, val)
	s.setComputed(id, val)
	if val == nil {
		s.propsUsed.del(id)
	} else {
		s.setUsed(id, val)
	}
	s.clearCache(id)
	return nil
}

// SetUsed is Style::set_used: set the used value of a property. Unlike the
// other accessors it does not accept custom properties.
func (s *Style) SetUsed(prop string, val Value) error {
	id, ok := nameToID[prop]
	if !ok {
		return errors.New("'" + prop + "' is not a recognized CSS property.")
	}
	return s.setUsedTo(id, val)
}

// setUsedTo is SetUsed for an interned property.
func (s *Style) setUsedTo(id propID, val Value) error {
	if subs := shorthandOf(id); subs != nil {
		for _, subProp := range subs {
			if err := s.setUsedTo(subProp, val); err != nil {
				return err
			}
		}
		return nil
	}
	if val == nil {
		s.propsUsed.del(id)
	} else {
		s.setUsed(id, val)
	}
	s.setNonFinal(id)
	return nil
}

// Get is Style::__get: the used or computed value of a property.
func (s *Style) Get(prop string) (Value, error) {
	id, ok := resolveProp(prop)
	if !ok {
		return nil, errors.New("'" + prop + "' is not a recognized CSS property.")
	}
	return s.get(id)
}

// get is Get for an interned property.
func (s *Style) get(id propID) (Value, error) {
	if v, ok := s.propsUsed.lookup(id); ok {
		return v, nil
	}

	if subs := shorthandOf(id); subs != nil {
		// Don't cache shorthand values, always use getter. If no dedicated
		// getter exists, use a simple fallback getter concatenating all
		// sub-property values
		if getter := getterOf(id); getter != nil {
			return getter(s, nil)
		}
		parts := make([]string, len(subs))
		for i, subProp := range subs {
			v, err := s.get(subProp)
			if err != nil {
				return nil, err
			}
			if vals, ok := toValSlice(v); ok {
				parts[i] = implodeVals(" ", vals)
			} else {
				parts[i] = phpStringify(v)
			}
		}
		return strings.Join(parts, " "), nil
	}

	computed := s.computed(id)
	var used Value
	if getter := getterOf(id); getter != nil {
		v, err := getter(s, computed)
		if err != nil {
			return nil, err
		}
		used = v
	} else {
		used = computed
	}
	if used == nil {
		s.propsUsed.del(id)
	} else {
		s.setUsed(id, used)
	}
	return used, nil
}

// mustGet is __get for the fixed internal properties, which cannot fail.
func (s *Style) mustGet(prop string) Value {
	v, err := s.Get(prop)
	if err != nil {
		panic(err)
	}
	return v
}

// mustGetID is mustGet for the interned internal properties.
func (s *Style) mustGetID(id propID) Value {
	v, err := s.get(id)
	if err != nil {
		panic(err)
	}
	return v
}

// ComputeProp is Style::compute_prop.
func (s *Style) ComputeProp(prop string, val Value) Value {
	if id, ok := exactPropID(prop); ok {
		return s.computeProp(id, val)
	}
	// Unknown names have no computer and no defaults: `inherit` computes to
	// null, other strings lower-case, as compute_prop does for them.
	return s.computeUnknown(prop, val)
}

// computeProp is ComputeProp for an interned property.
func (s *Style) computeProp(id propID, val Value) Value {
	// During style merge, the parent style is not available yet, so
	// temporarily use the initial value for `inherit` properties. The keyword
	// is properly resolved during inheritance
	if val == "inherit" && !isCustom(id) {
		val = defaultsFor(id)
	}

	// Check for values which are already computed
	str, ok := val.(string)
	if !ok {
		return val
	}

	// Resolve the CSS custom property value(s).
	str = replaceAllCSSVar(str, s)

	if computer := computerOf(id); computer != nil {
		return computer(s, str)
	}
	if str != "" {
		return strings.ToLower(str)
	}
	return nil
}

// computeUnknown is compute_prop for a name that is neither a defaults-table
// property nor a custom property (alias names included).
func (s *Style) computeUnknown(prop string, val Value) Value {
	if val == "inherit" && !IsCustomProperty(prop) {
		val = nil
	}
	str, ok := val.(string)
	if !ok {
		return val
	}
	str = replaceAllCSSVar(str, s)
	if str != "" {
		return strings.ToLower(str)
	}
	return nil
}

// Computed is Style::computed: the computed value of a property.
func (s *Style) Computed(prop string) Value {
	id, ok := exactPropID(prop)
	if !ok {
		return nil
	}
	return s.computed(id)
}

// computedByName is Style::computed keyed as its maps are: by the exact
// defaults-table or custom property name, with alias and unknown names having
// no computed value.
func (s *Style) computedByName(name string) Value {
	id, ok := exactPropID(name)
	if !ok {
		return nil
	}
	return s.computed(id)
}

// computed is Computed for an interned property.
func (s *Style) computed(id propID) Value {
	if v, ok := s.propsComputed.lookup(id); ok {
		return v
	}
	if !s.props.exists(id) && isCustom(id) {
		return nil
	}
	val := defaultsFor(id)
	if s.props.isset(id) {
		val = s.props.get(id)
	}
	computed := s.computeProp(id, val)
	if computed == nil {
		if isCustom(id) {
			return nil
		}
		computed = s.computeProp(id, defaultsFor(id))
	}
	s.setComputed(id, computed)
	return computed
}

// Inherit is Style::inherit: resolve inherited property values from the parent
// style (or the defaults without a parent).
func (s *Style) Inherit(parent *Style) {
	s.parentStyle = parent

	// Clear the computed font size, as it might depend on the parent font size
	s.propsComputed.del(idFontSize)
	s.propsUsed.del(idFontSize)

	if parent != nil {
		// For properties that inherit by default: When the cascade did not
		// result in a value, inherit the parent value.
		for _, ent := range parent.props.e {
			prop := ent.id
			if s.props.isset(prop) {
				continue
			}
			if !(inheritedByID(prop) || isCustom(prop)) {
				continue
			}
			parentVal := parent.computed(prop)
			if isCustom(prop) {
				s.setProp(prop, parentVal, false, true)
			} else {
				s.props.set(prop, parentVal)
				s.setComputed(prop, parentVal)
				s.propsUsed.del(prop)
			}
		}
	}

	// The second pass rewrites "inherit" values; setProp can mutate the key
	// list (custom properties), so only walk a snapshot when the style has any.
	hasInherit := false
	for _, ent := range s.props.e {
		if ent.v == "inherit" {
			hasInherit = true
			break
		}
	}
	if hasInherit {
		type inheritEntry struct {
			id  propID
			val Value
		}
		snapshot := make([]inheritEntry, 0, len(s.props.e))
		for _, ent := range s.props.e {
			snapshot = append(snapshot, inheritEntry{ent.id, ent.v})
		}
		for _, e := range snapshot {
			prop, val := e.id, e.val
			if val != "inherit" {
				continue
			}
			if parent != nil && parent.props.exists(prop) {
				parentVal := parent.computed(prop)
				if isCustom(prop) {
					s.setProp(prop, parentVal, false, true)
				} else {
					s.props.set(prop, parentVal)
					s.setComputed(prop, parentVal)
					s.propsUsed.del(prop)
				}
			} else {
				if isCustom(prop) {
					s.setProp(prop, "unset", false, true)
				} else {
					// Parent prop not set, use default
					s.props.set(prop, defaultsFor(prop))
					s.propsComputed.del(prop)
					s.propsUsed.del(prop)
				}
			}
		}
	}
}

// Merge is Style::merge: override properties with those of style.
func (s *Style) Merge(style *Style) {
	for _, ent := range style.props.e {
		prop, val := ent.id, ent.v
		important := style.importantProps.isset(prop)

		// `!important` declarations take precedence over normal ones
		if !important && s.importantProps.isset(prop) {
			continue
		}
		if important {
			s.importantProps.set(prop, true)
		}

		if isCustom(prop) {
			s.setProp(prop, val, important, true)
		} else {
			s.props.set(prop, val)
		}

		// Copy an existing computed value only for non-dependent properties;
		// otherwise it may be invalid for the current style
		if !dependentByID(prop) {
			if entry, ok := style.propsComputed.lookup(prop); ok {
				s.setComputed(prop, entry)
				s.propsUsed.del(prop)
			} else {
				s.propsComputed.del(prop)
				s.propsUsed.del(prop)
			}
		} else {
			s.propsComputed.del(prop)
			s.propsUsed.del(prop)
		}

		if style.propsSpecified.isset(prop) {
			s.propsSpecified.set(prop, true)
		}
	}

	// re-evaluate CSS variables
	hasCustom := false
	for _, ent := range s.props.e {
		if isCustom(ent.id) {
			hasCustom = true
			break
		}
	}
	if hasCustom {
		ids := make([]propID, 0, len(s.props.e))
		for _, ent := range s.props.e {
			ids = append(ids, ent.id)
		}
		for _, prop := range ids {
			if !isCustom(prop) {
				continue
			}
			s.setProp(prop, s.props.get(prop), s.importantProps.isset(prop), true)
		}
	}
}

// LengthInPt is Style::length_in_pt: resolve one or more lengths to points.
// Returns a float64, or the string "auto"/"none" when one of the lengths is
// one of those keywords.
func (s *Style) LengthInPt(length Value, refSize *float64) Value {
	fontSize := floatvalPHP(s.mustGetID(idFontSize))
	ref := fontSize
	if refSize != nil {
		ref = *refSize
	}

	lengths, ok := toValSlice(length)
	if !ok {
		lengths = []Value{length}
	}

	ret := 0.0
	for _, l := range lengths {
		if l == "auto" || l == "none" {
			return l
		}
		if isNumericValue(l) {
			ret += floatvalPHP(l)
			continue
		}
		var val *float64
		if str, ok := l.(string); ok {
			val = s.singleLengthInPt(str, ref, &fontSize)
		} else {
			val = s.singleLengthInPt(phpStringify(l), ref, &fontSize)
		}
		if val != nil {
			ret += *val
		}
	}
	return ret
}

// isNumericValue is PHP's is_numeric() on any value.
func isNumericValue(v Value) bool {
	switch x := v.(type) {
	case float64, int:
		return true
	case string:
		return isNumeric(x)
	default:
		return false
	}
}

// SingleLengthInPt is Style::single_length_in_pt: convert a length declaration
// to pt, or nil for invalid declarations.
func (s *Style) SingleLengthInPt(l string, refSize float64, fontSize *float64) *float64 {
	return s.singleLengthInPt(l, refSize, fontSize)
}

func (s *Style) singleLengthInPt(l string, refSize float64, fontSize *float64) *float64 {
	var fs float64
	if fontSize == nil {
		fs = floatvalPHP(s.mustGetID(idFontSize))
		fontSize = &fs
	}
	dpi := s.cfg.DPI

	key := lengthKey{l, dpi, refSize, *fontSize}
	if v, ok := s.cfg.lengths[key]; ok {
		return v
	}

	num, unit, ok := matchNumberUnit(l)
	if !ok {
		if matchIdentFunc(l) {
			rpn := parseFunc(l)
			value := s.evaluateFunc(rpn, refSize, fontSize)
			s.cfg.lengths[key] = value
			return value
		}
		s.cfg.lengths[key] = nil
		return nil
	}

	v := phpFloatCast(num)
	unit = strings.ToLower(unit)

	var value *float64
	switch unit {
	case "":
		// Legacy support for unitless values, not covered by spec
		value = floatPtr(v)
	case "%":
		value = floatPtr(v / 100 * refSize)
	case "px":
		value = floatPtr((v * 72) / dpi)
	case "pt":
		value = floatPtr(v)
	case "rem":
		rootStyle := s.rootStyle()
		rootFontSize := *fontSize
		if rootStyle != nil && rootStyle != s {
			rootFontSize = floatvalPHP(rootStyle.mustGetID(idFontSize))
		}
		value = floatPtr(v * rootFontSize)

		// Skip caching if the root style is not available yet, as to avoid
		// incorrectly cached values if the root font size is different from
		// the default
		if rootStyle == nil {
			return value
		}
	case "em":
		value = floatPtr(v * *fontSize)
	case "cm":
		value = floatPtr(v * 72 / 2.54)
	case "mm":
		value = floatPtr(v * 72 / 25.4)
	case "ex":
		// FIXME: em:ex ratio?
		value = floatPtr(v * *fontSize / 2)
	case "in":
		value = floatPtr(v * 72)
	case "pc":
		value = floatPtr(v * 12)
	default:
		// Invalid or unsupported declaration
		value = nil
	}

	s.cfg.lengths[key] = value
	return value
}

func (s *Style) rootStyle() *Style {
	if s.cfg.RootStyle == nil {
		return nil
	}
	return s.cfg.RootStyle()
}

func floatPtr(v float64) *float64 { return &v }

// parseVar is Style::parse_var: resolves the actual value of a used CSS custom
// property. The input is the whole content of the var() function, which can
// also include a fallback value. Returns nil for unresolvable variables.
func (s *Style) parseVar(variable string) Value {
	if containsString(s.varStack, variable) {
		return nil
	}
	s.varStack = append(s.varStack, variable)

	// Split property name and an optional fallback value.
	customProp := variable
	fallback := ""
	if i := strings.IndexByte(variable, ','); i >= 0 {
		customProp = variable[:i]
		fallback = trimPHP(variable[i+1:])
	}

	// Try to retrieve the custom property value, or use the fallback value if
	// the value could not be resolved.
	value := s.computedByName(customProp)
	if value == nil {
		value = fallback
	}

	// If the resolved value also has vars in it, resolve again.
	valueStr := replaceAllCSSVar(phpStringify(value), s)

	s.varStack = s.varStack[:len(s.varStack)-1]
	if valueStr == "" || valueStr == "0" {
		return nil
	}
	return valueStr
}

// MungeColor is Style::munge_color.
func (s *Style) MungeColor(color Value) Value { return ColorParse(color) }

// ComputedBottomSpacing is Style::computed_bottom_spacing.
func (s *Style) ComputedBottomSpacing(cbw float64) Value {
	if s.computedBottom.ok {
		return s.computedBottom.v
	}
	// Caching the bottom spacing independently of the given width is a bit
	// iffy, but should be okay, as the containing block should only
	// potentially change after a page break
	v := s.LengthInPt([]Value{
		s.mustGetID(idMarginBottom),
		s.mustGetID(idPaddingBottom),
		s.mustGetID(idBorderBottomWidth),
	}, &cbw)
	s.computedBottom = maybeVal{v, true}
	return v
}

// GetFontFamilyRaw is Style::get_font_family_raw.
func (s *Style) GetFontFamilyRaw() string {
	return trimChars(s.props.get(idFontFamily).(string), " \t\n\r\x0B\"'")
}

// GetFontFamilyComputed is Style::get_font_family_computed.
func (s *Style) GetFontFamilyComputed() []string {
	v := s.computed(idFontFamily)
	if vals, ok := v.([]string); ok {
		return vals
	}
	return nil
}

// GetBorderProperties is Style::get_border_properties.
func (s *Style) GetBorderProperties() map[string]map[string]Value {
	side := func(name string) map[string]Value {
		return map[string]Value{
			"width": s.mustGet("border_" + name + "_width"),
			"style": s.mustGet("border_" + name + "_style"),
			"color": s.mustGet("border_" + name + "_color"),
		}
	}
	return map[string]map[string]Value{
		"top":    side("top"),
		"bottom": side("bottom"),
		"right":  side("right"),
		"left":   side("left"),
	}
}

// HasBorderRadius is Style::has_border_radius.
func (s *Style) HasBorderRadius() bool {
	if s.hasBorderRadius != nil {
		return *s.hasBorderRadius
	}
	// Use a fixed ref size here. We don't know the border-box width here and
	// font size might be 0.
	ref := 12.0
	tl := floatvalPHP(s.LengthInPt(s.mustGetID(idBorderTopLeftRadius), &ref))
	tr := floatvalPHP(s.LengthInPt(s.mustGetID(idBorderTopRightRadius), &ref))
	br := floatvalPHP(s.LengthInPt(s.mustGetID(idBorderBottomRightRadius), &ref))
	bl := floatvalPHP(s.LengthInPt(s.mustGetID(idBorderBottomLeftRadius), &ref))

	v := tl+tr+br+bl > 0
	s.hasBorderRadius = &v
	return v
}

// ResolveBorderRadius is Style::resolve_border_radius: the final border-radius
// 4-tuple of top-left, top-right, bottom-right and bottom-left radius.
func (s *Style) ResolveBorderRadius(borderBox [4]float64, renderBox *[4]float64) [4]float64 {
	rb := borderBox
	if renderBox != nil {
		rb = *renderBox
	}
	useCache := renderBox == nil || *renderBox == borderBox
	if useCache && s.resolvedBorderRb != nil {
		return *s.resolvedBorderRb
	}

	x, y, w, h := borderBox[0], borderBox[1], borderBox[2], borderBox[3]

	// Resolve percentages relative to width, as long as we have no support
	// for per-axis radii
	tl := floatvalPHP(s.LengthInPt(s.mustGetID(idBorderTopLeftRadius), &w))
	tr := floatvalPHP(s.LengthInPt(s.mustGetID(idBorderTopRightRadius), &w))
	br := floatvalPHP(s.LengthInPt(s.mustGetID(idBorderBottomRightRadius), &w))
	bl := floatvalPHP(s.LengthInPt(s.mustGetID(idBorderBottomLeftRadius), &w))

	if tl+tr+br+bl > 0 {
		rx, ry, rw, rh := rb[0], rb[1], rb[2], rb[3]

		tOffset := y - ry
		rOffset := rx + rw - x - w
		bOffset := ry + rh - y - h
		lOffset := x - rx

		if tl > 0 {
			tl = maxF(tl+(tOffset+lOffset)/2, 0)
		}
		if tr > 0 {
			tr = maxF(tr+(tOffset+rOffset)/2, 0)
		}
		if br > 0 {
			br = maxF(br+(bOffset+rOffset)/2, 0)
		}
		if bl > 0 {
			bl = maxF(bl+(bOffset+lOffset)/2, 0)
		}

		if tl+bl > rh {
			f := rh / (tl + bl)
			tl = f * tl
			bl = f * bl
		}
		if tr+br > rh {
			f := rh / (tr + br)
			tr = f * tr
			br = f * br
		}
		if tl+tr > rw {
			f := rw / (tl + tr)
			tl = f * tl
			tr = f * tr
		}
		if bl+br > rw {
			f := rw / (bl + br)
			bl = f * bl
			br = f * br
		}
	}

	values := [4]float64{tl, tr, br, bl}
	if useCache {
		s.resolvedBorderRb = &values
	}
	return values
}

func maxF(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}

func minF(a, b float64) float64 {
	if a < b {
		return a
	}
	return b
}

// resolveURL is Stylesheet::resolve_url via the config's URL context.
func (s *Style) resolveURL(val Value, resolveBlobs bool) string {
	var path string
	if val == nil || val == "" || strings.EqualFold(phpStringify(val), "none") {
		path = "none"
	} else if url, quote, ok := matchCSSURLFn(phpStringify(val)); ok {
		switch quote {
		case '"':
			url = strings.ReplaceAll(url, `\"`, `"`)
		case '\'':
			url = strings.ReplaceAll(url, `\'`, `'`)
		default:
			url = strings.ReplaceAll(url, `\(`, `(`)
			url = strings.ReplaceAll(url, `\)`, `)`)
		}
		if resolveBlobs && strings.Contains(url, "blob://") {
			blob := ""
			if v, ok := s.cfg.Blobs[url[7:]]; ok {
				blob = v
			}
			url = blob
		}
		path = BuildURL(s.cfg.Protocol, s.cfg.Host, s.cfg.BasePath, url, s.cfg.Chroot)

		if path != "" && !strings.HasPrefix(path, "blob:") {
			protocol := explodeURLProtocol(path)
			rules, ok := s.cfg.AllowedProtocols[protocol]
			if !ok {
				s.cfg.warn("Permission denied on " + path + ". The communication protocol is not supported.")
				path = ""
			}
			for _, rule := range rules {
				result, message := rule(path)
				if result != true {
					s.cfg.warn("Error loading " + path + ": " + message)
					path = ""
				}
			}
		}

		if path == "" {
			path = "none"
		}
	} else {
		path = "none"
	}
	return path
}

// explodeURLProtocol is Helpers::explode_url's protocol part.
func explodeURLProtocol(url string) string {
	u := phpParseURL(url)
	if u.hasScheme {
		scheme := strings.ToLower(u.scheme)
		if scheme != "file" && scheme != "phar" && len(scheme) > 1 {
			return scheme + "://"
		}
	}
	if i := strings.Index(url, "://"); i >= 0 {
		return strings.ToLower(url[:i+3])
	}
	return "file://"
}

func containsString(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// trimPHP trims PHP's default trim characters.
func trimPHP(s string) string {
	return strings.Trim(s, " \t\n\r\x00\x0B")
}

func trimChars(s, cutset string) string {
	return strings.Trim(s, cutset)
}

// toValSlice converts a PHP list array value to a []Value.
func toValSlice(v Value) ([]Value, bool) {
	switch x := v.(type) {
	case *Color:
		// the PHP color array in insertion order
		if x.CMYK {
			return []Value{x.Comp[0], x.Comp[1], x.Comp[2], x.Comp[3],
				x.Comp[0], x.Comp[1], x.Comp[2], x.Comp[3], x.Alpha, x.Hex}, true
		}
		if x.Valid {
			return []Value{x.Comp[0], x.Comp[1], x.Comp[2], nil, x.Alpha, x.Hex,
				x.Comp[0], x.Comp[1], x.Comp[2]}, true
		}
		return []Value{nil, nil, nil, nil, x.Alpha, x.Hex}, true
	case []Value:
		return x, true
	case []string:
		out := make([]Value, len(x))
		for i, s := range x {
			out[i] = s
		}
		return out, true
	case []Transform:
		out := make([]Value, len(x))
		for i, t := range x {
			out[i] = t
		}
		return out, true
	case []ContentPart:
		out := make([]Value, len(x))
		for i, p := range x {
			out[i] = p
		}
		return out, true
	case []CounterDef:
		out := make([]Value, len(x))
		for i, c := range x {
			out[i] = c
		}
		return out, true
	case [2]Value:
		return []Value{x[0], x[1]}, true
	case [2]float64:
		return []Value{x[0], x[1]}, true
	case [3]Value:
		return []Value{x[0], x[1], x[2]}, true
	case [][2]string:
		out := make([]Value, len(x))
		for i, p := range x {
			out[i] = []Value{p[0], p[1]}
		}
		return out, true
	}
	return nil, false
}

// NonFinalUsed reports how many used values Reset would drop, for layout's
// reset check mode.
func (s *Style) NonFinalUsed() int { return len(s.nonFinalUsed.e) }
