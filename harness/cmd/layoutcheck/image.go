// The image resolver of layoutcheck: the production image package
// (Image/Cache::resolve_url, Helpers::dompdf_getimagesize and the GD
// conversions), so the harness exercises the code the renderer uses.

package main

import (
	"path/filepath"

	"github.com/onpaysb/dompdf-go/dompdf"
	"github.com/onpaysb/dompdf-go/frame"
	"github.com/onpaysb/dompdf-go/image"
)

// brokenImage is Cache::$broken_image: the bundled placeholder SVG.
func brokenImage() string {
	return filepath.Join(rootDir, "lib", "res", "broken_image.svg")
}

// newImageCache returns a document's image cache over the harness's dompdf
// options (chroot, protocol rules, temp dir).
func newImageCache(opts *dompdf.Options) *image.Cache {
	return image.NewCache(opts)
}

// imageResolver returns the Tree.ResolveImage hook of a document: raw URLs
// are resolved as Cache::resolve_url, resolved ones measured as
// dompdf_getimagesize (FrameDecorator\Image::get_intrinsic_dimensions).
func imageResolver(cache *image.Cache, protocol, host, basePath string) func(url string) frame.ImageInfo {
	resolved := map[string]bool{}
	return func(url string) frame.ImageInfo {
		if url == cache.BrokenImage() || resolved[url] {
			size := cache.Size(url)
			return frame.ImageInfo{URL: url, Width: size.Width, Height: size.Height, Broken: url == cache.BrokenImage()}
		}
		path, _, message := cache.ResolveURL(url, protocol, host, basePath)
		resolved[path] = true
		size := cache.Size(path)
		return frame.ImageInfo{URL: path, Width: size.Width, Height: size.Height, Broken: message != ""}
	}
}

// readImageURL reads a resolved image URL: a file:// path, a data URI or a
// remote URL (nil when it can't be read).
func readImageURL(full string) []byte {
	return image.ReadURL(full)
}
