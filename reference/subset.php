<?php

/**
 * Subsets a TrueType font with php-font-lib as Cpdf does, for comparing with the Go subsetter.
 *
 * Usage: php subset.php <font.ttf> <out.ttf> <code points, comma separated>
 */

require __DIR__ . '/vendor/autoload.php';

use FontLib\BinaryStream;
use FontLib\Font;

[$_, $file, $out, $codes] = $argv;
$subset = array_map('intval', explode(',', $codes));
sort($subset);

$font = Font::load($file);
$font->parse();
$font->setSubset($subset);
$font->reduce();
touch($out);
$font->open($out, BinaryStream::modeReadWrite);
$font->encode(["OS/2"]);
$font->close();
