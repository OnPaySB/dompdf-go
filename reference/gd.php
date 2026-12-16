<?php

/**
 * GD dumps for the image decoder comparison (harness/cmd/imagecheck).
 *
 * Usage: php gd.php <mode> <file>
 *
 * Modes:
 *   decode    imagecreatefrom* as a canonical JSON dump (pixels as RGBA hex,
 *             palette images with their palette, transparent index and
 *             colorsTotal)
 *   convert   Adapter/CPDF::_convert_to_png's GD steps as a canonical JSON
 *             dump (the PNG's IHDR/PLTE/tRNS and its decoded pixels)
 */

require __DIR__ . '/vendor/autoload.php';

use Dompdf\Helpers;

if ($argc < 3) {
    fwrite(STDERR, "Usage: php gd.php <decode|convert> <file>\n");
    exit(2);
}

[$_, $mode, $file] = $argv;

function typeOf(string $file): string
{
    [, , $type] = Helpers::dompdf_getimagesize($file);
    return $type;
}

function loadGD(string $file, string $type)
{
    switch ($type) {
        case 'jpeg':
            return imagecreatefromjpeg($file);
        case 'png':
            return imagecreatefrompng($file);
        case 'gif':
            return imagecreatefromgif($file);
        case 'bmp':
            return Helpers::imagecreatefrombmp($file);
        case 'webp':
            return imagecreatefromwebp($file);
    }
    return null;
}

// The 7-bit GD alpha to the 8-bit PNG alpha, as gdImagePngCtxEx writes it
function alpha8(int $a): int
{
    return 255 - (($a << 1) + ($a >> 6));
}

function dumpGD($im): array
{
    $w = imagesx($im);
    $h = imagesy($im);
    $out = [
        'w' => $w,
        'h' => $h,
        'truecolor' => (bool) imageistruecolor($im),
        'transparent' => imagecolortransparent($im),
        'colorsTotal' => imagecolorstotal($im),
    ];
    $hash = hash_init('sha1');
    if (!$out['truecolor']) {
        $pal = '';
        for ($i = 0; $i < imagecolorstotal($im); $i++) {
            $c = imagecolorsforindex($im, $i);
            $pal .= sprintf('%02x%02x%02x%02x', $c['red'], $c['green'], $c['blue'], $c['alpha']);
        }
        $out['palette'] = $pal;
    }
    $pix = '';
    for ($y = 0; $y < $h; $y++) {
        for ($x = 0; $x < $w; $x++) {
            if ($out['truecolor']) {
                $c = imagecolorat($im, $x, $y);
                $px = sprintf('%02x%02x%02x%02x', ($c >> 16) & 0xff, ($c >> 8) & 0xff, $c & 0xff, alpha8(($c >> 24) & 0x7f));
                hash_update($hash, pack('C4', ($c >> 16) & 0xff, ($c >> 8) & 0xff, $c & 0xff, alpha8(($c >> 24) & 0x7f)));
            } else {
                $idx = imagecolorat($im, $x, $y);
                $px = sprintf('%02x', $idx);
                hash_update($hash, pack('C', $idx));
            }
            $pix .= $px;
        }
    }
    $out['pixsha1'] = hash_final($hash);
    if ($w * $h <= (1 << 19)) {
        $out['pixels'] = $pix;
    }
    return $out;
}

function dumpPNG(string $png): array
{
    $im = imagecreatefromstring($png);
    $out = ['ihdr' => bin2hex(substr($png, 16, 13))];
    $i = 8;
    $out['chunks'] = '';
    while ($i < strlen($png)) {
        $n = unpack('N', substr($png, $i, 4))[1];
        $t = substr($png, $i + 4, 4);
        $out['chunks'] .= $t;
        if ($t === 'PLTE') {
            $out['plte'] = bin2hex(substr($png, $i + 8, $n));
        }
        if ($t === 'tRNS') {
            $out['trns'] = bin2hex(substr($png, $i + 8, $n));
        }
        $i += 12 + $n;
    }
    // The decoded pixels as RGBA8 (8-bit alpha), for comparison with a Go
    // decode of the same PNG
    $w = imagesx($im);
    $h = imagesy($im);
    $out['w'] = $w;
    $out['h'] = $h;
    $hash = hash_init('sha1');
    $pix = '';
    for ($y = 0; $y < $h; $y++) {
        for ($x = 0; $x < $w; $x++) {
            if (imageistruecolor($im)) {
                $c = imagecolorat($im, $x, $y);
                $px = sprintf('%02x%02x%02x%02x', ($c >> 16) & 0xff, ($c >> 8) & 0xff, $c & 0xff, alpha8(($c >> 24) & 0x7f));
                hash_update($hash, pack('C4', ($c >> 16) & 0xff, ($c >> 8) & 0xff, $c & 0xff, alpha8(($c >> 24) & 0x7f)));
            } else {
                $idx = imagecolorat($im, $x, $y);
                $c = imagecolorsforindex($im, $idx);
                $px = sprintf('%02x%02x%02x%02x', $c['red'], $c['green'], $c['blue'], alpha8($c['alpha']));
                hash_update($hash, pack('C4', $c['red'], $c['green'], $c['blue'], alpha8($c['alpha'])));
            }
            $pix .= $px;
        }
    }
    $out['pixsha1'] = hash_final($hash);
    if ($w * $h <= (1 << 19)) {
        $out['pixels'] = $pix;
    }
    return $out;
}

$type = typeOf($file);

switch ($mode) {
    case 'decode':
        $im = loadGD($file, $type);
        if ($im === false || $im === null) {
            echo json_encode(['error' => 'decode failed']);
            break;
        }
        echo json_encode(dumpGD($im));
        break;

    case 'convert':
        // Adapter/CPDF::_convert_to_png's GD steps
        $im = loadGD($file, $type);
        if ($im === false || $im === null) {
            echo json_encode(['error' => 'conversion failed']);
            break;
        }
        imageinterlace($im, false);
        ob_start();
        imagepng($im);
        $png = ob_get_clean();
        $out = dumpPNG($png);
        $out['type'] = $type;
        echo json_encode($out);
        break;

    default:
        fwrite(STDERR, "unknown mode $mode\n");
        exit(2);
}
