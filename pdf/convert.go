package pdf

// Adapter/CPDF::_convert_to_png's GD work: GIF, BMP and WebP images are
// decoded (imagecreatefrom$type) and written back as PNG (imageinterlace off,
// then imagepng) for Cpdf to embed.

// ConvertImageToPNG converts a GIF, BMP or WebP image to the PNG
// _convert_to_png writes, or nil when the image cannot be decoded.
func ConvertImageToPNG(data []byte, typ string) []byte {
	var im *gdImage
	switch typ {
	case "gif":
		im = gdCreateFromGIF(data)
	case "bmp":
		// Helpers::imagecreatefrombmp (native GD with the fallback parser)
		im = gdCreateFromBMP(data)
	case "webp":
		im = gdCreateFromWebP(data)
	default:
		return nil
	}
	if im == nil {
		return nil
	}
	// imageinterlace($im, false) then imagepng($im, $filename)
	return im.pngBytes()
}
