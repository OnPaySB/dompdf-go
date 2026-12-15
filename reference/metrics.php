<?php

/**
 * Dumps the FontMetrics behaviour the M4 tasks cover, to compare with Go's font package.
 *
 * Usage: php metrics.php <rootDir> <fontDir> <chrootDir> <fontsDir> [--ratio=N]
 *
 * The dump is one record per line, fields separated by tabs (text fields escaped with
 * \\, \t, \n, \r): type, family, font lookups (before and after registration, with the
 * default font switched mid-run), registerFont results, text widths, font heights and
 * baselines, mapTextToFonts runs, warnings, and the installed-fonts.json it wrote.
 */

ini_set('display_errors', 'stderr');

require __DIR__ . '/vendor/autoload.php';

use Dompdf\Dompdf;
use Dompdf\Options;

$args = array_values(array_filter(array_slice($argv, 1), fn ($a) => !str_starts_with($a, '--')));
$flags = [];
foreach (array_slice($argv, 1) as $a) {
    if (preg_match('/^--([^=]+)=(.*)$/', $a, $m)) {
        $flags[$m[1]] = $m[2];
    }
}
[$rootDir, $fontDir, $chrootDir, $fontsDir] = $args;
$ratio = (float) ($flags['ratio'] ?? 1.1);

$options = new Options(['fontDir' => $fontDir, 'fontCache' => $fontDir]);
$options->setRootDir($rootDir);
$options->setChroot([$chrootDir]);
$options->setFontHeightRatio($ratio);

$dompdf = new Dompdf($options);
$fm = $dompdf->getFontMetrics();

function esc($s)
{
    return str_replace(["\\", "\t", "\n", "\r"], ["\\\\", "\\t", "\\n", "\\r"], (string) $s);
}

function line(...$fields)
{
    echo implode("\t", array_map('esc', $fields)), "\n";
}

function fmt($v)
{
    return sprintf('%.10f', $v);
}

// getType
foreach ([
    "normal normal", "bold normal", "bold italic", "italic", "oblique", "700", "100",
    "900 italic", "200 oblique", "bold", "1200", "500", "BOLD", "Italic", "", "normal bold",
    "300 oblique", "500 Oblique", "1000", "400 italic", "400", "600 italic",
] as $t) {
    line("type", $t, $fm->getType($t));
}

// getFamily
foreach (["helvetica", "'Serif'", "DejaVu Sans", "MONOSPACE", "missing", "arimo", "']'"] as $f) {
    $v = $fm->getFamily($f);
    line("family", $f, $v === null ? "null" : implode(",", array_keys($v)));
}

// getFont, direct lookups (before registration)
$families = [
    "serif", "sans-serif", "monospace", "fixed", "courier", "helvetica", "times", "times-roman",
    "zapfdingbats", "symbol", "dejavu sans", "dejavu sans mono", "dejavu serif",
    "'Serif'", '"helvetica"', "HELVETICA", "Arimo", "missing",
];
$subtypes = [
    "normal", "bold", "italic", "bold_italic", "100", "200", "300", "500", "600", "800", "900",
    "700_italic", "BOLD", "Italic", "bold italic", "", "0", "weird", "normal ",
];
foreach ($families as $family) {
    foreach ($subtypes as $subtype) {
        $font = $fm->getFont($family, $subtype);
        line("font", "serif", $family, $subtype, $font ?? "null");
    }
}

// getFont, fallback lookups (nil family, empty and "0" families), with the default font switched
foreach (["serif", "helvetica", "dejavu sans", "missing-font"] as $defaultFont) {
    $options->setDefaultFont($defaultFont);
    foreach (["normal", "bold", "italic", "bold_italic", "100", "bold_italic", "300_italic"] as $subtype) {
        $font = $fm->getFont(null, $subtype);
        line("font", $defaultFont, "NULL", $subtype, $font ?? "null");
    }
    foreach (["", "0"] as $family) {
        foreach (["normal", "bold"] as $subtype) {
            $font = $fm->getFont($family, $subtype);
            line("font", $defaultFont, $family === "" ? '""' : $family, $subtype, $font ?? "null");
        }
    }
}
$options->setDefaultFont("serif");

// registerFont (@font-face loading)
$regCases = [
    ["Arimo", "normal", "normal", $fontsDir . "/Arimo-Regular.ttf"],
    ["Arimo", "700", "normal", $fontsDir . "/Arimo-Bold.ttf"],
    ["Arimo", "normal", "italic", "data:font/ttf;base64," . base64_encode(file_get_contents($fontsDir . "/Arimo-Regular.ttf"))],
    ["Arimo", "normal", "oblique", "https://example.com/font.ttf"],
    ["Arimo", "bold", "italic", $rootDir . "/lib/fonts/mustRead.html"],
    ["Arimo2", "normal", "normal", $rootDir . "/lib/fonts/DejaVuSans.ttf"],
];
foreach ($regCases as [$family, $weight, $style, $uri]) {
    $ok = $fm->registerFont(["family" => $family, "weight" => $weight, "style" => $style], $uri);
    line("reg", $family, $weight, $style, $ok ? "ok" : "fail");
}

// getFont and getFamily after registration
foreach (["arimo", "Arimo", "arimo2", "arimo3"] as $family) {
    foreach (["normal", "bold", "italic", "bold_italic"] as $subtype) {
        $font = $fm->getFont($family, $subtype);
        line("font", "serif", $family, $subtype, $font ?? "null");
    }
    $v = $fm->getFamily($family);
    line("family", $family, $v === null ? "null" : implode(",", array_keys($v)));
}

// Text widths, font heights and baselines for every core font, Arimo and DejaVu Sans
$metricFonts = [];
foreach ([
    ["courier", "normal"], ["courier", "bold"], ["courier", "italic"], ["courier", "bold_italic"],
    ["helvetica", "normal"], ["helvetica", "bold"], ["helvetica", "italic"], ["helvetica", "bold_italic"],
    ["times", "normal"], ["times", "bold"], ["times", "italic"], ["times", "bold_italic"],
    ["times-roman", "normal"], ["zapfdingbats", "normal"], ["zapfdingbats", "bold"], ["symbol", "normal"],
    ["serif", "normal"], ["sans-serif", "normal"], ["monospace", "normal"], ["fixed", "italic"],
    ["dejavu sans", "normal"], ["dejavu sans", "bold"], ["dejavu sans", "italic"], ["dejavu sans", "bold_italic"],
    ["dejavu serif", "normal"], ["dejavu serif", "bold"], ["dejavu sans mono", "normal"], ["dejavu sans mono", "bold"],
    ["arimo", "normal"], ["arimo", "bold"], ["arimo", "italic"], ["ARIMO", "normal"], ["arimo2", "normal"],
] as [$family, $subtype]) {
    $font = $fm->getFont($family, $subtype);
    if ($font !== null) {
        $metricFonts[] = $font;
    }
}

$sizes = [6, 8, 9.5, 10, 11, 12, 13.5, 16, 24, 36, 72];
$texts = [
    "Hello, world",
    "Arimo regular text, 0123456789.",
    "Ąćęłńóśźż ÀÉÎÕÜ Ωμέγα Привет עברית العربية ✓ ✗ ★ → ∑ ∞ ﬁ ﬂ Ǆ ǅ",
    "Mono 0123456789 {}[] äöü ÅÆØ €£¥ “quotes” — … • ½ ¼ ‰",
    " ",
    "   ",
    "a",
    "",
    "The quick brown fox jumps over the lazy dog, again and again and again",
    "a\tb\nc",
];
$spacings = [[0, 0], [1.5, 0], [0, -0.25], [2, 0.5]];

foreach ($metricFonts as $font) {
    foreach ($sizes as $size) {
        foreach ($texts as $text) {
            foreach ($spacings as [$ws, $cs]) {
                line("w", $font, fmt($size), fmt($ws), fmt($cs), $text, fmt($fm->getTextWidth($text, $font, $size, $ws, $cs)));
            }
        }
        line("h", $font, fmt($size), fmt($fm->getFontHeight($font, $size)));
        line("b", $font, fmt($size), fmt($fm->getFontBaseline($font, $size)));
    }
}

// mapTextToFonts
$mapCases = [
    ["AB", ["dejavu sans", "serif"], "normal", -1, true],
    ["AΩB", ["helvetica", "dejavu sans"], "normal", -1, true],
    ["AΩ字✓B", ["helvetica", "dejavu sans", "serif"], "normal", 1, true],
    ["a\tb\nc", ["dejavu sans"], "normal", -1, true],
    ["ΩΩ", ["helvetica"], "normal", -1, true],
    ["", ["helvetica"], "normal", -1, true],
    ["ABC", ["missing", "serif"], "bold", -1, true],
    ["AΩB", ["helvetica", "dejavu sans"], "normal", -1, false],
    ["Hello Ω", ["serif"], "normal", 2, true],
];
foreach ($mapCases as $i => [$text, $families, $subtype, $count, $returnSubstring]) {
    line("mapcase", (string) $i, $text, implode(",", $families), $subtype, (string) $count, $returnSubstring ? "1" : "0");
    foreach ($fm->mapTextToFonts($text, $families, $subtype, $count, $returnSubstring) as $start => $info) {
        line("map", (string) $i, (string) $start, $info["font"] ?? "null", (string) $info["length"], $info["text"] ?? "");
    }
}

// warnings
global $_dompdf_warnings;
foreach ($_dompdf_warnings ?? [] as $warning) {
    line("warn", $warning);
}

// the installed-fonts.json the registrations wrote
line("json", file_get_contents($fontDir . "/installed-fonts.json"));
