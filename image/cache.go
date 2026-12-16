// This file ports Image/Cache.php: resolving image URLs (local files with
// chroot checks, data URIs, remote URLs when enabled), the allowed-protocols
// rules, the broken-image fallback and the per-document image cache.

package image

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/onpaysb/dompdf-go/css"
	"github.com/onpaysb/dompdf-go/font"
)

// Options is the part of dompdf's Options.php that Cache::resolve_url reads.
type Options interface {
	// Chroot is Options::getChroot.
	Chroot() []string
	// AllowedProtocols is Options::getAllowedProtocols.
	AllowedProtocols() map[string][]font.ProtocolRule
	// TempDir is Options::getTempDir.
	TempDir() string
	// RootDir is Options::getRootDir (for the bundled broken image).
	RootDir() string
	// ImageByteSizeLimitNum is Options::getImageByteSizeLimit as a number
	// (negative for no limit).
	ImageByteSizeLimitNum() float64
}

// BrokenImageURI is Cache::$broken_image: the bundled placeholder used when
// lib/res/broken_image.svg is missing.
const BrokenImageURI = "data:image/svg+xml;charset=utf8,%3C?xml version='1.0'?%3E%3Csvg width='64' height='64' xmlns='http://www.w3.org/2000/svg'%3E%3Cg%3E%3Crect stroke='%23666666' id='svg_1' height='60.499994' width='60.166667' y='1.666669' x='1.999998' stroke-width='1.5' fill='none'/%3E%3Cline stroke-linecap='null' stroke-linejoin='null' id='svg_3' y2='59.333253' x2='59.749916' y1='4.333415' x1='4.250079' stroke-width='1.5' stroke='%23999999' fill='none'/%3E%3Cline stroke-linecap='null' stroke-linejoin='null' id='svg_4' y2='59.999665' x2='4.062838' y1='3.750342' x1='60.062164' stroke-width='1.5' stroke='%23999999' fill='none'/%3E%3C/g%3E%3C/svg%3E"

// ErrorMessage is Cache::$error_message.
const ErrorMessage = "Image not found or type unknown"

// Cache is dompdf's Image\Cache: it resolves image URLs and caches the
// results per document. One instance per document, as the PHP statics are
// per process (identical documents produce identical output either way).
type Cache struct {
	opts       Options
	cache      map[string]string            // Cache::$_cache
	tempImages map[string]map[string]string // Cache::$tempImages
	svgRefs    map[string][]string          // Cache::$svgRefs
	sizes      map[string]ImageInfo         // dompdf_getimagesize's static $cache
	warnings   []string                     // $_dompdf_warnings
	broken     string

	// WarnSink is the shared $_dompdf_warnings list of one document: warnings
	// are appended there too, in recording order with the other sources.
	WarnSink *[]string
}

// NewCache starts a document's image cache.
func NewCache(opts Options) *Cache {
	c := &Cache{
		opts:       opts,
		cache:      map[string]string{},
		tempImages: map[string]map[string]string{},
		svgRefs:    map[string][]string{},
		sizes:      map[string]ImageInfo{},
	}
	c.broken = BrokenImageURI
	if opts != nil {
		if p := filepath.Join(filepath.FromSlash(opts.RootDir()), "lib", "res", "broken_image.svg"); fileExists(p) {
			if real := phpRealpath(p); real != "" {
				c.broken = real
			}
		}
	}
	return c
}

// BrokenImage returns Cache::$broken_image.
func (c *Cache) BrokenImage() string { return c.broken }

// IsBroken is Cache::is_broken.
func (c *Cache) IsBroken(url string) bool { return url == c.broken }

// Warnings returns the recorded warnings ($ _dompdf_warnings), oldest first.
func (c *Cache) Warnings() []string { return c.warnings }

// imageException is Dompdf\Exception\ImageException: the errors that
// Cache::resolve_url catches and turns into the broken image.
type imageException struct{ msg string }

func (e *imageException) Error() string { return e.msg }

// ResolveURL is Image/Cache::resolve_url: it resolves and fetches an image,
// returning the local path (or data URI of the broken image), the image type
// and an error message when the image could not be resolved. The returned
// path is BrokenImage() in that case.
func (c *Cache) ResolveURL(url, protocol, host, basePath string) (string, string, string) {
	fullURL := ""
	tempFile := ""
	resolved, typ, message := "", "", ""

	err := func() error {
		full := css.BuildURL(protocol, host, basePath, url, c.opts.Chroot())
		if full == nil {
			return &imageException{"Unable to parse image URL " + url + "."}
		}
		fullURL = *full

		parsedProtocol, _, _, _ := css.ExplodeURL(fullURL)
		protocol = strings.ToLower(parsedProtocol)
		isDataURI := strings.HasPrefix(protocol, "data:")

		rules, ok := c.opts.AllowedProtocols()[protocol]
		if !ok {
			return &imageException{"Permission denied on " + url + ". The communication protocol is not supported."}
		}
		for _, rule := range rules {
			if ok, message := rule(fullURL); !ok {
				return &imageException{"Error loading " + url + ": " + message}
			}
		}

		if protocol == "file://" {
			resolved = fullURL
		} else if prev, ok := c.cache[fullURL]; ok {
			resolved = prev
		} else {
			tmpDir := c.opts.TempDir()
			f, err := os.CreateTemp(tmpDir, "ca_dompdf_img_")
			if err != nil {
				return &imageException{"Unable to create temporary image in " + tmpDir}
			}
			resolved = f.Name()
			tempFile = resolved

			var imageData []byte
			if isDataURI {
				if _, _, data, ok := ParseDataURI(url); ok {
					imageData = data
				}
			} else {
				imageData = ReadURL(fullURL)
			}
			if imageData == nil {
				if isDataURI {
					return &imageException{"Data-URI could not be parsed"}
				}
				return &imageException{"Image not found"}
			}
			if err := os.WriteFile(resolved, imageData, 0666); err != nil {
				return &imageException{"Unable to create temporary image in " + tmpDir}
			}
			c.cache[fullURL] = resolved
		}

		// Check if the local file is readable
		content := ReadURL(resolved)
		if content == nil || len(content) == 0 {
			return &imageException{"Image not readable or empty"}
		}

		size := c.imageSize(resolved, content)
		if !(size.Width != 0 && size.Height != 0 && isAcceptedType(size.Type)) {
			return &imageException{"Image type unknown"}
		}

		maxImageBytes := c.opts.ImageByteSizeLimitNum()
		if size.Width <= 0 || size.Height <= 0 || (maxImageBytes > 0 && (size.Bytes <= 0 || size.Bytes > maxImageBytes)) {
			return &imageException{"Image dimensions or size exceed the configured limit"}
		}

		if size.Type == "svg" {
			return c.scanSVGReferences(resolved, fullURL, protocol, host, basePath)
		}
		return nil
	}()

	if err != nil {
		if tempFile != "" {
			os.Remove(tempFile)
		}
		resolved = c.broken
		size := c.imageSize(resolved, nil)
		typ = size.Type
		message = ErrorMessage
		c.recordWarning(err.Error() + " \n " + url)
		if fullURL != "" {
			c.cache[fullURL] = resolved
		}
		return resolved, typ, message
	}

	size := c.imageSize(resolved, nil)
	return resolved, size.Type, message
}

// isAcceptedType is the in_array($type, [...], true) of resolve_url.
func isAcceptedType(typ string) bool {
	switch typ {
	case "gif", "png", "jpeg", "bmp", "svg", "webp":
		return true
	}
	return false
}

// imageSize is Helpers::dompdf_getimagesize with its per-file cache.
func (c *Cache) imageSize(file string, content []byte) ImageInfo {
	if info, ok := c.sizes[file]; ok {
		return info
	}
	if content == nil {
		content = ReadURL(file)
	}
	info := ImageSize(content)
	c.sizes[file] = info
	return info
}

// DetectType is Cache::detect_type.
func (c *Cache) DetectType(file string) string {
	return c.imageSize(file, nil).Type
}

// Size returns the dompdf_getimagesize result of a resolved image URL.
func (c *Cache) Size(file string) ImageInfo {
	return c.imageSize(file, nil)
}

// recordWarning collects a warning as Helpers::record_warnings does for
// warnings and notices.
func (c *Cache) recordWarning(msg string) {
	c.warnings = append(c.warnings, msg)
	if c.WarnSink != nil {
		*c.WarnSink = append(*c.WarnSink, msg)
	}
}

// AddTempImage is Cache::addTempImage: a converted version of an image file.
func (c *Cache) AddTempImage(filePath, tempPath, key string) {
	if key == "" {
		key = "default"
	}
	if c.tempImages[filePath] == nil {
		c.tempImages[filePath] = map[string]string{}
	}
	c.tempImages[filePath][key] = tempPath
}

// GetTempImage is Cache::getTempImage.
func (c *Cache) GetTempImage(filePath, key string) string {
	if key == "" {
		key = "default"
	}
	return c.tempImages[filePath][key]
}

// Clear is Cache::clear: it unlinks every cached and converted image except
// the bundled broken image.
func (c *Cache) Clear() {
	for _, file := range c.cache {
		if file == c.broken {
			continue
		}
		os.Remove(file)
	}
	for _, versions := range c.tempImages {
		for _, file := range versions {
			if file == c.broken {
				continue
			}
			os.Remove(file)
		}
	}
	c.cache = map[string]string{}
	c.tempImages = map[string]map[string]string{}
	c.svgRefs = map[string][]string{}
}

// scanSVGReferences is the xml_parser part of resolve_url: <image> elements
// in an SVG file are resolved in turn (with circular-reference detection) so
// a restricted nested resource breaks the outer image. The scan is
// tag-based; the full XML port lands with M15.
func (c *Cache) scanSVGReferences(resolved, fullURL, protocol, host, basePath string) error {
	if _, ok := c.svgRefs[fullURL]; !ok {
		c.svgRefs[fullURL] = []string{}
	}
	parsedProtocol, parsedHost, parsedPath, _ := css.ExplodeURL(fullURL)
	content := ReadURL(resolved)
	if content == nil {
		return nil
	}
	for _, attrs := range svgImageTags(content) {
		urls := []string{attrs["xlink:href"], attrs["href"]}
		for _, inner := range urls {
			if inner == "" {
				continue
			}
			innerFull := css.BuildURL(parsedProtocol, parsedHost, parsedPath, inner, c.opts.Chroot())
			if innerFull == nil || *innerFull == "" {
				return &imageException{"This SVG document references a resource that could not be resolved."}
			}
			if err := detectCircularRef(c.svgRefs, fullURL, *innerFull); err != nil {
				return err
			}
			c.svgRefs[fullURL] = append(c.svgRefs[fullURL], *innerFull)
			_, _, message := c.ResolveURL(inner, parsedProtocol, parsedHost, parsedPath)
			if message != "" {
				return &imageException{"This SVG document references a restricted resource. " + message}
			}
		}
	}
	return nil
}

// detectCircularRef is Cache::detectCircularRef.
func detectCircularRef(svgRefs map[string][]string, src, target string) error {
	refs, ok := svgRefs[target]
	if !ok {
		return nil
	}
	for _, ref := range refs {
		if ref == src {
			return &imageException{"Circular external SVG image reference detected."}
		}
		if err := detectCircularRef(svgRefs, src, ref); err != nil {
			return err
		}
	}
	return nil
}

// svgImageTags returns the lower-cased attributes of every <image> element.
func svgImageTags(content []byte) []map[string]string {
	var out []map[string]string
	s := string(content)
	lower := strings.ToLower(s)
	for i := 0; ; {
		j := strings.Index(lower[i:], "<image")
		if j < 0 {
			break
		}
		j += i
		end := strings.IndexByte(lower[j:], '>')
		if end < 0 {
			break
		}
		tag := s[j+1 : j+end]
		attrs := map[string]string{}
		for _, kv := range splitTagAttrs(tag) {
			attrs[strings.ToLower(kv[0])] = kv[1]
		}
		out = append(out, attrs)
		i = j + end
	}
	return out
}

// splitTagAttrs splits a start tag into name/value pairs (values unquoted).
func splitTagAttrs(tag string) [][2]string {
	var out [][2]string
	i := 0
	// skip the element name
	for i < len(tag) && tag[i] != ' ' && tag[i] != '\t' && tag[i] != '\n' && tag[i] != '\r' {
		i++
	}
	for i < len(tag) {
		for i < len(tag) && (tag[i] == ' ' || tag[i] == '\t' || tag[i] == '\n' || tag[i] == '\r' || tag[i] == '/') {
			i++
		}
		start := i
		for i < len(tag) && tag[i] != '=' && tag[i] != ' ' && tag[i] != '\t' && tag[i] != '\n' && tag[i] != '\r' {
			i++
		}
		name := tag[start:i]
		for i < len(tag) && (tag[i] == ' ' || tag[i] == '\t' || tag[i] == '\n' || tag[i] == '\r') {
			i++
		}
		if name == "" || i >= len(tag) || tag[i] != '=' {
			continue
		}
		i++
		for i < len(tag) && (tag[i] == ' ' || tag[i] == '\t' || tag[i] == '\n' || tag[i] == '\r') {
			i++
		}
		value := ""
		if i < len(tag) && (tag[i] == '"' || tag[i] == '\'') {
			q := tag[i]
			i++
			start = i
			for i < len(tag) && tag[i] != q {
				i++
			}
			value = tag[start:i]
			i++
		} else {
			start = i
			for i < len(tag) && tag[i] != ' ' && tag[i] != '\t' && tag[i] != '\n' && tag[i] != '\r' {
				i++
			}
			value = tag[start:i]
		}
		out = append(out, [2]string{name, value})
	}
	return out
}

func fileExists(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

// phpRealpath is PHP's realpath: the absolute, symlink-resolved path, or ""
// when it does not exist.
func phpRealpath(p string) string {
	if p == "" {
		return ""
	}
	abs, err := filepath.Abs(p)
	if err != nil {
		return ""
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return ""
	}
	return resolved
}
