package css

import (
	"slices"
	"sync"
)

// parsedSheet is what parsing one CSS text adds to a Stylesheet. It is shared
// by documents and never written to.
type parsedSheet struct {
	rules     []*Rule // in add_style order
	pageRules []PageRule
	blobs     map[string]string
	blobOrder []string
	warnings  []string
}

type sheetKey struct {
	origin Origin // part of every rule and its specificity
	css    string
}

// sheetCache keeps parsed stylesheets across documents, as a worker renders the
// same few templates again and again. It is keyed by the text itself, so an
// edited file cannot be served stale, and emptied past sheetCacheLimit bytes
// of text. A nil entry marks a text whose parse belongs to one document.
var (
	sheetMu    sync.Mutex
	sheetCache = map[sheetKey]*parsedSheet{}
	sheetBytes int
)

const sheetCacheLimit = 8 << 20

// parseShared is ParseCSS through the cache. Only @import (which loads files)
// and @font-face (which registers fonts) read or change anything outside the
// stylesheet, so a text with either is parsed for every document.
func (s *Stylesheet) parseShared(css string) {
	key := sheetKey{s.currentOrigin, css}
	sheetMu.Lock()
	p, ok := sheetCache[key]
	sheetMu.Unlock()
	if !ok {
		p = parseSheet(s.currentOrigin, css)
		if len(css) <= sheetCacheLimit {
			sheetMu.Lock()
			if sheetBytes+len(css) > sheetCacheLimit {
				clear(sheetCache)
				sheetBytes = 0
			}
			if _, raced := sheetCache[key]; !raced {
				sheetCache[key] = p
				sheetBytes += len(css)
			}
			sheetMu.Unlock()
		}
	}
	if p == nil {
		s.ParseCSS(css, nil)
		return
	}
	s.add(p)
}

// parseSheet parses css on its own, or returns nil when its parse has effects
// outside the stylesheet.
func parseSheet(origin Origin, css string) *parsedSheet {
	p := &parsedSheet{}
	scratch := New(Config{Warnings: &p.warnings})
	scratch.currentOrigin = origin
	scratch.dry = true
	scratch.ParseCSS(css, nil)
	if scratch.external {
		return nil
	}
	p.rules = scratch.orderedRules()
	slices.SortFunc(p.rules, func(a, b *Rule) int { return a.Seq - b.Seq })
	p.pageRules, p.blobs, p.blobOrder = scratch.pageRules, scratch.blobs, scratch.blobOrder
	return p
}

// add applies a parsed text as parsing it here would: the rules numbered on
// from this stylesheet's own, then the @page blocks, blobs and warnings.
func (s *Stylesheet) add(p *parsedSheet) {
	rules := make([]Rule, len(p.rules))
	for i, r := range p.rules {
		rules[i] = *r
		rules[i].Seq = s.order
		s.order++
		if _, ok := s.styles[r.Selector]; !ok {
			s.keyOrder = append(s.keyOrder, r.Selector)
		}
		s.styles[r.Selector] = append(s.styles[r.Selector], &rules[i])
	}
	s.pageRules = append(s.pageRules, p.pageRules...)
	for _, k := range p.blobOrder {
		if _, ok := s.blobs[k]; !ok {
			s.blobOrder = append(s.blobOrder, k)
		}
		s.blobs[k] = p.blobs[k]
	}
	for _, w := range p.warnings {
		s.warn(w)
	}
}
