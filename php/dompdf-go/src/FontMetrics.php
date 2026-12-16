<?php

namespace Onpay\DompdfGo;

/**
 * Font lookups for canvas text (Dompdf\FontMetrics). The binary resolves the
 * font when it draws, so getFont() returns the family and subtype for
 * Canvas::page_text() instead of a font file.
 */
class FontMetrics
{
    /**
     * Returns the font for a family and subtype (FontMetrics::getFont).
     */
    public function getFont(string|null $familyRaw, string $subtypeRaw = 'normal'): array
    {
        return [$familyRaw ?? 'serif', $subtypeRaw];
    }
}
