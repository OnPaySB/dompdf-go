// The production implementation of pdf.Images: image type detection and the
// GIF/BMP/WebP to PNG conversions of Adapter/CPDF::image, keeping the
// converted files as Cache::addTempImage does.

package image

import (
	"os"

	"github.com/onpaysb/dompdf-go/pdf"
	"github.com/onpaysb/dompdf-go/svg"
)

// GDImages resolves image files for pdf.Canvas.Image, as
// Helpers::dompdf_getimagesize and Adapter/CPDF::_convert_to_png do.
type GDImages struct {
	Cache *Cache
}

// NewGDImages returns the image resolver of a document's canvas.
func NewGDImages(cache *Cache) *GDImages { return &GDImages{Cache: cache} }

// Type returns the image type of a file (Cache::detect_type).
func (g *GDImages) Type(file string) string {
	return g.Cache.DetectType(file)
}

// ToPNG converts a GIF, BMP or WebP file to PNG and returns the PNG file, or
// "" when it can't. Converted files are registered as Cache::getTempImage
// does and reused.
func (g *GDImages) ToPNG(file, typ string) string {
	if tmp := g.Cache.GetTempImage(file, "default"); tmp != "" && fileExists(tmp) {
		return tmp
	}
	data := ReadURL(file)
	if data == nil {
		return ""
	}
	png := pdf.ConvertImageToPNG(data, typ)
	if png == nil {
		return ""
	}
	tmpDir := g.Cache.opts.TempDir()
	f, err := os.CreateTemp(tmpDir, typ+"_dompdf_img_")
	if err != nil {
		return ""
	}
	name := f.Name()
	f.Close()
	os.Remove(name)
	name += ".png"
	if err := os.WriteFile(name, png, 0666); err != nil {
		return ""
	}
	g.Cache.AddTempImage(file, name, "default")
	return name
}

// BrokenImage is the image drawn when a conversion fails (Cache::$broken_image).
func (g *GDImages) BrokenImage() string {
	return g.Cache.BrokenImage()
}

// DrawSVG draws an SVG file on the PDF, and reports false when it can't.
func (g *GDImages) DrawSVG(c *pdf.Cpdf, file string, x, y, w, h float64) bool {
	return svg.Draw(c, file, g.Cache.opts.RootDir()+"/lib/fonts", func() []byte { return ReadURL(file) }, x, y, w, h)
}
