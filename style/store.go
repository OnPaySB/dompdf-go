package style

import (
	"strings"
	"sync"
)

// propID is an interned property name. Canonical (defaults table) properties
// are numbered in PHP's $_defaults order; CSS custom properties (--*) get
// dynamic IDs above them, as their names are an open set.
type propID int32

var (
	numCanonicalProp = len(defaultsTable)

	customMu    sync.RWMutex
	customNames []string // custom name, indexed by ID-customPropBase
)

// buildPropIDs interns the canonical names and the alias names.
func buildPropIDs() ([]string, map[string]propID, map[string]propID) {
	names := make([]string, len(defaultsTable))
	ids := make(map[string]propID, len(defaultsTable)+len(propsAlias))
	exact := make(map[string]propID, len(defaultsTable))
	for i, e := range defaultsTable {
		names[i] = e.prop
		ids[e.prop] = propID(i)
		exact[e.prop] = propID(i)
	}
	for alias, target := range propsAlias {
		ids[alias] = ids[target]
	}
	return names, ids, exact
}

var canonicalNames, nameToID, exactIDs = buildPropIDs()
var customIDs = map[string]propID{}

// customPropBase is the first dynamic (custom property) ID.
const customPropBase = propID(1 << 20)

// internCustom assigns a stable ID to a custom property name. The name is
// cloned: parsed names are slices of document buffers that must not be
// retained. The table grows with the distinct custom property names seen by
// the process; entries are small and IDs cannot be recycled while styles
// reference them.
func internCustom(name string) propID {
	customMu.RLock()
	id, ok := customIDs[name]
	customMu.RUnlock()
	if ok {
		return id
	}
	customMu.Lock()
	defer customMu.Unlock()
	if id, ok := customIDs[name]; ok {
		return id
	}
	id = customPropBase + propID(len(customNames))
	name = strings.Clone(name)
	customIDs[name] = id
	customNames = append(customNames, name)
	return id
}

// isCustom reports whether an ID denotes a custom property.
func isCustom(id propID) bool { return id >= customPropBase }

// resolveProp maps a property name to its ID: canonical names and aliases to
// their canonical ID, custom property names to an interned ID, and unknown
// names to !ok. SetProp's dash normalisation is the caller's job.
func resolveProp(name string) (propID, bool) {
	if id, ok := nameToID[name]; ok {
		return id, true
	}
	if IsCustomProperty(name) {
		return internCustom(name), true
	}
	return 0, false
}

// exactPropID maps an exact defaults-table or custom property name to its ID,
// without alias resolution: Style::computed and Style::compute_prop key their
// maps by the literal name, so an alias name has no computed value of its own.
func exactPropID(name string) (propID, bool) {
	if id, ok := exactIDs[name]; ok {
		return id, true
	}
	if IsCustomProperty(name) {
		return internCustom(name), true
	}
	return 0, false
}

// propName is the stored property name of an ID (canonical or custom).
func propName(id propID) string {
	if int(id) < numCanonicalProp {
		return canonicalNames[id]
	}
	customMu.RLock()
	defer customMu.RUnlock()
	return customNames[int(id)-int(customPropBase)]
}

// mustPropID resolves a fixed property name at init time.
func mustPropID(name string) propID {
	id, ok := nameToID[name]
	if !ok {
		panic("style: unknown property " + name)
	}
	return id
}

// propMap is one property map of a Style: values keyed by interned property
// ID in PHP array insertion order, with array_key_exists (exists) and isset
// semantics. Entries are one slice of (ID, value) pairs in insertion order;
// a dense index gives O(1) access to canonical properties once a map holds
// enough entries for it to pay off, and custom property IDs (an open set)
// fall back to a linear scan, which stays cheap as styles hold few of them.
// A presence-only map stores no values (the value slot stays nil), for
// _important_props, _props_specified and the non-final used marks.
type propMap struct {
	e            []entry  // insertion order of the present keys
	idx          []uint16 // canonical propID -> position+1 in e (0 absent)
	presenceOnly bool
	// noIdx marks a map that outgrew uint16 positions (only possible with
	// tens of thousands of custom properties); it scans from then on.
	noIdx bool
}

// maxIdxPos is the largest position+1 the dense index can hold.
const maxIdxPos = 1<<16 - 1

// entry is one stored property: the ID and its value.
type entry struct {
	id propID
	v  Value
}

// idxAllocThreshold is the map size from which the dense index pays for its
// allocation; smaller maps scan their few entries instead.
const idxAllocThreshold = 6

// pos returns the position of id, or -1 when absent.
func (m *propMap) pos(id propID) int {
	if int(id) < len(m.idx) {
		p := m.idx[id]
		if p == 0 {
			return -1
		}
		return int(p) - 1
	}
	for i := range m.e {
		if m.e[i].id == id {
			return i
		}
	}
	return -1
}

// set assigns a value, keeping the position of an existing key and appending
// otherwise, as PHP array assignment does.
func (m *propMap) set(id propID, v Value) {
	if p := m.pos(id); p >= 0 {
		if !m.presenceOnly {
			m.e[p].v = v
		}
		return
	}
	if m.e == nil {
		m.e = make([]entry, 0, idxAllocThreshold+2)
	}
	m.e = append(m.e, entry{id, v})
	if len(m.e) > maxIdxPos {
		m.idx, m.noIdx = nil, true
		return
	}
	if !isCustom(id) {
		m.ensureIdx()
		if m.idx != nil {
			m.idx[id] = uint16(len(m.e))
		}
	}
}

// del removes a key, as PHP's unset compacts the array.
func (m *propMap) del(id propID) {
	p := m.pos(id)
	if p < 0 {
		return
	}
	m.e = append(m.e[:p], m.e[p+1:]...)
	if m.idx != nil {
		if !isCustom(id) {
			m.idx[id] = 0
		}
		for i := p; i < len(m.e); i++ {
			if k := m.e[i].id; int(k) < len(m.idx) {
				m.idx[k] = uint16(i + 1)
			}
		}
	}
}

// ensureIdx allocates the dense index once the map is large enough for it,
// indexing the entries already present.
func (m *propMap) ensureIdx() {
	if m.idx != nil || m.noIdx || len(m.e) < idxAllocThreshold {
		return
	}
	idx := make([]uint16, numCanonicalProp)
	for i := range m.e {
		if k := m.e[i].id; !isCustom(k) {
			idx[k] = uint16(i + 1)
		}
	}
	m.idx = idx
}

// exists is PHP's array_key_exists.
func (m *propMap) exists(id propID) bool { return m.pos(id) >= 0 }

// isset is PHP's isset: the key is present and its value is not null. A
// presence-only map holds no values, so every present key is set.
func (m *propMap) isset(id propID) bool {
	p := m.pos(id)
	if p < 0 {
		return false
	}
	return m.presenceOnly || m.e[p].v != nil
}

// get returns the stored value, or nil when the key is absent (as a map read
// does). Present keys may hold nil.
func (m *propMap) get(id propID) Value {
	p := m.pos(id)
	if p < 0 {
		return nil
	}
	return m.e[p].v
}

// lookup is the two-value read: it distinguishes an absent key from a stored
// nil value.
func (m *propMap) lookup(id propID) (Value, bool) {
	p := m.pos(id)
	if p < 0 {
		return nil, false
	}
	return m.e[p].v, true
}

// clone copies a propMap as PHP array assignment does.
func (m *propMap) clone() propMap {
	c := propMap{
		e:            append([]entry(nil), m.e...),
		presenceOnly: m.presenceOnly,
		noIdx:        m.noIdx,
	}
	if m.idx != nil {
		c.idx = append([]uint16(nil), m.idx...)
	}
	return c
}
