// Resource fetching for the worker's resource callbacks: the seam the engine
// consults before reading any URL or file from its own filesystem.

package dompdf

import (
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
)

// MemoryLimit is PHP's ini_get('memory_limit') the Options constructor fills
// imageByteSizeLimit with (Options::__construct). The CLI and worker override
// it from their --memory-limit flag.
var MemoryLimit = "1G"

// ResourceFetcher fetches a document's resources (images, stylesheets, fonts,
// files) on behalf of the engine: the worker protocol's client implements it.
// It returns the content and whether the URL was handled; when ok is false the
// engine falls back to its own filesystem and network.
type ResourceFetcher func(url string) (data []byte, ok bool)

// SetResourceFetcher installs the fetcher consulted before local reads
// (Dompdf has no PHP counterpart: it is the worker's resource callback).
func (d *Dompdf) SetResourceFetcher(f ResourceFetcher) { d.fetcher = f }

// fetch reads a URL or path through the fetcher when one is set. data: URIs
// are never delegated: they are self-contained.
func (d *Dompdf) fetch(url string) ([]byte, bool) {
	if d.fetcher == nil {
		return nil, false
	}
	if strings.HasPrefix(strings.ToLower(url), "data:") {
		return nil, false
	}
	return d.fetcher(url)
}

// fetchFile reads a resource as a local file: through the fetcher first, then
// from disk. The result is materialized to a temp file when the fetcher served
// it, so the frozen image and svg layers can read it.
func (d *Dompdf) fetchFile(url string) (string, bool) {
	data, ok := d.fetch(url)
	if !ok {
		return "", false
	}
	name := filepath.Join(d.options.TempDir(), "dompdf-res-"+hashName(url))
	if err := os.WriteFile(name, data, 0o600); err != nil {
		return "", false
	}
	return name, true
}

// getFileContent is Helpers::getFileContent for loadHtmlFile: the fetcher
// first, then the file or URL contents and the HTTP response headers (for the
// charset sniffing).
func (d *Dompdf) getFileContent(uri string) ([]byte, []string) {
	if data, ok := d.fetch(uri); ok {
		return data, nil
	}
	return getFileContent(uri, d.options.RootDir())
}

// hashName is a stable file name for a fetched URL.
func hashName(url string) string {
	sum := sha256.Sum256([]byte(url))
	const hex = "0123456789abcdef"
	var b strings.Builder
	for _, v := range sum[:12] {
		b.WriteByte(hex[v>>4])
		b.WriteByte(hex[v&15])
	}
	return b.String()
}
