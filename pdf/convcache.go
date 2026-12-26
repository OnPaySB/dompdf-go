package pdf

import (
	"crypto/sha256"
	"sync"
)

// pngConverted is the GD round trip of one PNG: the encoded colour plane, and
// the soft-mask plane when the source has an alpha channel (nil otherwise).
type pngConverted struct {
	mask, plain []byte
}

func (p *pngConverted) size() int { return len(p.mask) + len(p.plain) }

// convCache keeps converted PNGs across documents, so a long-running worker
// converts each logo once instead of once per document. A conversion is a pure
// function of the file's bytes and ImageShortcuts, and the planes are never
// written to after encoding, so reuse cannot change any document's output. The
// key is a SHA-256 of the bytes: documents of different users share the cache,
// so a crafted collision must not swap one image for another.
var convCache = pngCache{limit: 64 << 20}

type convKey struct {
	sum       [sha256.Size]byte
	shortcuts bool
}

// convEntry is one conversion, possibly still running: done is closed once
// conv is set.
type convEntry struct {
	done chan struct{}
	conv *pngConverted
}

// pngCache is a bounded map of conversions. It is emptied when the encoded
// planes pass limit, which only costs converting again.
type pngCache struct {
	mu      sync.Mutex
	entries map[convKey]*convEntry
	bytes   int
	limit   int
}

// get returns the conversion of data, running convert at most once per content
// even when documents ask for it at the same time. The lock is not held while
// converting, so other images are not blocked. A failed conversion (nil) is
// not kept.
func (c *pngCache) get(data []byte, convert func([]byte) *pngConverted) *pngConverted {
	key := convKey{sum: sha256.Sum256(data), shortcuts: ImageShortcuts}

	c.mu.Lock()
	if e, ok := c.entries[key]; ok {
		c.mu.Unlock()
		<-e.done
		return e.conv
	}
	e := &convEntry{done: make(chan struct{})}
	if c.entries == nil {
		c.entries = map[convKey]*convEntry{}
	}
	c.entries[key] = e
	c.mu.Unlock()

	// Runs on a panic too, so a waiting document is never left hanging
	defer func() {
		c.mu.Lock()
		c.store(key, e)
		c.mu.Unlock()
		close(e.done)
	}()
	e.conv = convert(data)

	return e.conv
}

// store accounts for a finished conversion, dropping it when it failed or is
// larger than the whole cache, and emptying the cache when it no longer fits.
func (c *pngCache) store(key convKey, e *convEntry) {
	if c.entries[key] != e {
		return // the cache was emptied meanwhile
	}
	if e.conv == nil || e.conv.size() > c.limit {
		delete(c.entries, key)
		return
	}
	if c.bytes+e.conv.size() > c.limit {
		c.entries = map[convKey]*convEntry{key: e}
		c.bytes = 0
	}
	c.bytes += e.conv.size()
}
