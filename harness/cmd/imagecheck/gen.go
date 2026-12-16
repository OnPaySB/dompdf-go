// Generated edge cases for the image decoder comparison: JPEG subsampling
// variants, BMP flavours and GIF/WebP features, written with PHP's GD so both
// sides read the same files.

package main

import (
	"os"
	"os/exec"
	"path/filepath"
)

const genScript = `<?php
$dir = $argv[1];

// JPEG: 4:4:4, 4:2:2 and odd sizes (imagejpeg's quality 90)
$im = imagecreate(23, 17);
imagecolorallocate($im, 200, 30, 60);
imagecolorallocate($im, 10, 220, 90);
imagefilledrectangle($im, 2, 3, 15, 12, 1);
imagejpeg($im, "$dir/gen-yuv444.jpg", 90);

$im = imagecreate(60, 40);
for ($i = 0; $i < 60; $i++) { imageline($im, $i, 0, $i, 39, ($i * 7) % 255); }
imagejpeg($im, "$dir/gen-yuv422.jpg", 85);

$im = imagecreate(61, 41);
for ($i = 0; $i < 61; $i++) { imageline($im, $i, 0, $i, 40, ($i * 13) % 255); }
imagejpeg($im, "$dir/gen-odd.jpg", 75);

// BMP: 16-bit (imagebmp writes 24-bit; hand-encode the others)
$im = imagecreate(9, 6);
imagecolorallocate($im, 255, 0, 0); imagecolorallocate($im, 0, 0, 255);
for ($y = 0; $y < 6; $y++) { for ($x = 0; $x < 9; $x++) { imagesetpixel($im, $x, $y, ($x + $y) % 2); } }
imagebmp($im, "$dir/gen-24.bmp");

bmpWrite("$dir/gen-16.bmp", 5, 4, 16, function ($x, $y) {
    $r = ($x * 5) & 31; $g = ($y * 7) & 31; $b = (($x + $y) * 3) & 31;
    return ($r << 10) | ($g << 5) | $b; // 555
});
bmpWrite("$dir/gen-32.bmp", 5, 4, 32, function ($x, $y) {
    return (0xff << 24) | (($x * 40) << 16) | (($y * 60) << 8) | (($x * $y * 10) & 0xff);
});
bmpWriteTopDown("$dir/gen-topdown.bmp", 4, 3, 24, function ($x, $y) {
    return (($x * 60) << 16) | (($y * 90) << 8) | 0x30;
});

// GIF: transparency, 2 colors and interlaced
$im = imagecreate(6, 4);
$t = imagecolorallocate($im, 255, 255, 255);
$f = imagecolorallocate($im, 10, 20, 200);
imagefilledrectangle($im, 0, 0, 5, 3, $t);
imagefilledrectangle($im, 1, 1, 4, 2, $f);
imagecolortransparent($im, $t);
imagegif($im, "$dir/gen-trans.gif");

$im = imagecreate(2, 2);
imagecolorallocate($im, 255, 0, 0);
imagecolorallocate($im, 0, 0, 255);
imagesetpixel($im, 1, 1, 1);
imagegif($im, "$dir/gen-2color.gif");

$im = imagecreate(17, 11);
for ($i = 0; $i < 30; $i++) { imagecolorallocate($im, $i * 8, 255 - $i * 8, $i * 5); }
for ($y = 0; $y < 11; $y++) { for ($x = 0; $x < 17; $x++) { imagesetpixel($im, $x, $y, ($x * $y) % 30); } }
imageinterlace($im, true);
imagegif($im, "$dir/gen-interlaced.gif");

// WebP: lossless and with alpha
$im = imagecreatetruecolor(13, 9);
for ($y = 0; $y < 9; $y++) { for ($x = 0; $x < 13; $x++) { imagesetpixel($im, $x, $y, ($x * 20 << 16) | ($y * 25 << 8) | (($x + $y) * 12)); } }
imagewebp($im, "$dir/gen-lossy.webp", 80);
imagepalettetotruecolor($im);
imagealphablending($im, false);
imagesavealpha($im, true);
for ($y = 0; $y < 9; $y++) { for ($x = 0; $x < 13; $x++) { imagesetpixel($im, $x, $y, imagecolorallocatealpha($im, $x * 15, $y * 20, 100, ($x + $y) % 128)); } }
imagewebp($im, "$dir/gen-alpha.webp", 90);

function bmpHeader(int $w, int $h, int $bits, int $pixelBytes, callable $px, bool $topdown): string
{
    $row = intdiv($w * $bits + 31, 32) * 4;
    $data = '';
    for ($yi = 0; $yi < $h; $yi++) {
        $y = $topdown ? $yi : $h - 1 - $yi;
        $line = '';
        for ($x = 0; $x < $w; $x++) {
            $v = $px($x, $y);
            if ($bits === 32) { $line .= pack('V', $v); }
            elseif ($bits === 24) { $line .= substr(pack('V', $v), 0, 3); }
            else { $line .= pack('v', $v); }
        }
        $data .= str_pad($line, $row, "\0");
    }
    $size = 54 + strlen($data);
    $hdr = 'BM' . pack('VvvV', $size, 0, 0, 54);
    $info = pack('VllvvVVllVV', 40, $w, $topdown ? -$h : $h, 1, $bits, 0, strlen($data), 0, 0, 0, 0);
    return $hdr . $info . $data;
}

function bmpWrite(string $path, int $w, int $h, int $bits, callable $px): void
{
    file_put_contents($path, bmpHeader($w, $h, $bits, 0, $px, false));
}

function bmpWriteTopDown(string $path, int $w, int $h, int $bits, callable $px): void
{
    file_put_contents($path, bmpHeader($w, $h, $bits, 0, $px, true));
}
`

func genCases(outDir string) {
	script := filepath.Join(outDir, "gen.php")
	if _, err := os.Stat(script); err == nil {
		return
	}
	if err := os.WriteFile(script, []byte(genScript), 0o644); err != nil {
		panic(err)
	}
	cmd := exec.Command("php", script, outDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		panic(string(out) + err.Error())
	}
}
