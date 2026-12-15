<?php

/**
 * Writes the UFM metrics php-font-lib generates for a TrueType font, as dompdf does when it installs one.
 *
 * Usage: php ufm.php <font.ttf> <out.ufm>
 */

require __DIR__ . '/vendor/autoload.php';

use FontLib\Font;

[$_, $file, $out] = $argv;
$font = Font::load($file);
$font->parse();
$font->saveAdobeFontMetrics($out);
$font->close();
