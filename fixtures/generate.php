<?php

/**
 * Generate the feature fixtures in fixtures/features, their images and fonts, and fixtures/index.md.
 *
 * Usage: php fixtures/generate.php
 *
 * Each fixture is small and covers one checklist task (the "task" column in index.md). Options for
 * reference/render.php go in <name>.json beside the HTML. Generated images are deterministic, so
 * running this again gives the same files.
 */

$dir = __DIR__ . '/features';
$assets = $dir . '/assets';
@mkdir($assets, 0777, true);

// ---------------------------------------------------------------------------------------------
// Assets

/**
 * Write a PNG with any colour type and bit depth, from rows of samples.
 */
function png(string $path, int $w, int $h, int $colorType, int $bitDepth, callable $pixel, array $extra = [], bool $interlace = false): void
{
    $channels = [0 => 1, 2 => 3, 3 => 1, 4 => 2, 6 => 4][$colorType];
    $packRow = function (array $samples) use ($bitDepth): string {
        if ($bitDepth === 16) {
            return pack('n*', ...$samples);
        }
        if ($bitDepth === 8) {
            return pack('C*', ...$samples);
        }
        $out = '';
        $acc = 0;
        $bits = 0;
        foreach ($samples as $s) {
            $acc = ($acc << $bitDepth) | $s;
            $bits += $bitDepth;
            if ($bits === 8) {
                $out .= chr($acc);
                $acc = 0;
                $bits = 0;
            }
        }
        if ($bits > 0) {
            $out .= chr($acc << (8 - $bits));
        }
        return $out;
    };
    $raw = '';
    $passes = $interlace
        ? [[0, 0, 8, 8], [4, 0, 8, 8], [0, 4, 4, 8], [2, 0, 4, 4], [0, 2, 2, 4], [1, 0, 2, 2], [0, 1, 1, 2]]
        : [[0, 0, 1, 1]];
    foreach ($passes as [$x0, $y0, $dx, $dy]) {
        for ($y = $y0; $y < $h; $y += $dy) {
            $samples = [];
            for ($x = $x0; $x < $w; $x += $dx) {
                array_push($samples, ...(array) $pixel($x, $y));
            }
            if ($samples) {
                $raw .= "\0" . $packRow($samples);
            }
        }
    }
    $chunk = fn (string $type, string $data) => pack('N', strlen($data)) . $type . $data . pack('N', crc32($type . $data));
    $png = "\x89PNG\r\n\x1a\n" . $chunk('IHDR', pack('NNCCCCC', $w, $h, $bitDepth, $colorType, 0, 0, $interlace ? 1 : 0));
    foreach ($extra as $type => $data) {
        $png .= $chunk($type, $data);
    }
    $png .= $chunk('IDAT', gzcompress($raw, 9)) . $chunk('IEND', '');
    file_put_contents($path, $png);
    assert(count([$channels]) === 1);
}

// Deterministic test pattern: a gradient with a diagonal band
$grad = fn ($x, $y, $w, $h) => [(int) (255 * $x / max(1, $w - 1)), (int) (255 * $y / max(1, $h - 1)), (($x + $y) % 16) < 8 ? 200 : 40];

png("$assets/gray8.png", 40, 30, 0, 8, fn ($x, $y) => [(int) (255 * $x / 39)]);
png("$assets/gray1.png", 40, 30, 0, 1, fn ($x, $y) => [(($x >> 2) + ($y >> 2)) & 1]);
png("$assets/gray16.png", 40, 30, 0, 16, fn ($x, $y) => [(int) (65535 * $y / 29)]);
png("$assets/gray-alpha.png", 40, 30, 4, 8, fn ($x, $y) => [(int) (255 * $x / 39), (int) (255 * $y / 29)]);
png("$assets/rgb8.png", 40, 30, 2, 8, fn ($x, $y) => $grad($x, $y, 40, 30));
png("$assets/rgb16.png", 40, 30, 2, 16, fn ($x, $y) => array_map(fn ($v) => $v * 257, $grad($x, $y, 40, 30)));
png("$assets/rgba8.png", 40, 30, 6, 8, fn ($x, $y) => [...$grad($x, $y, 40, 30), (int) (255 * $x / 39)]);
png("$assets/rgb-interlaced.png", 40, 30, 2, 8, fn ($x, $y) => $grad($x, $y, 40, 30), [], true);
png("$assets/rgb-trns.png", 40, 30, 2, 8, fn ($x, $y) => ($x < 20 ? [255, 0, 0] : $grad($x, $y, 40, 30)), ['tRNS' => pack('nnn', 255, 0, 0)]);
$palette = '';
for ($i = 0; $i < 16; $i++) {
    $palette .= chr($i * 17) . chr(255 - $i * 17) . chr(($i * 64) & 255);
}
png("$assets/palette4.png", 40, 30, 3, 4, fn ($x, $y) => [($x + $y) % 16], ['PLTE' => $palette]);
png("$assets/palette8.png", 40, 30, 3, 8, fn ($x, $y) => [($x + $y) % 16], ['PLTE' => $palette]);
png("$assets/palette8-trns.png", 40, 30, 3, 8, fn ($x, $y) => [($x + $y) % 16], ['PLTE' => $palette, 'tRNS' => implode('', array_map(fn ($i) => chr($i * 17), range(0, 15)))]);
png("$assets/palette2-trns.png", 40, 30, 3, 2, fn ($x, $y) => [($x >> 3) % 4], ['PLTE' => substr($palette, 0, 12), 'tRNS' => "\x00\xff"]);

$img = imagecreatetruecolor(60, 40);
for ($y = 0; $y < 40; $y++) {
    for ($x = 0; $x < 60; $x++) {
        [$r, $g, $b] = $grad($x, $y, 60, 40);
        imagesetpixel($img, $x, $y, imagecolorallocate($img, $r, $g, $b));
    }
}
imagejpeg($img, "$assets/photo.jpg", 85);
$gray = imagecreatetruecolor(60, 40);
imagecopy($gray, $img, 0, 0, 0, 0, 60, 40);
imagefilter($gray, IMG_FILTER_GRAYSCALE);
imagejpeg($gray, "$assets/photo-gray.jpg", 85);
imageinterlace($img, true);
imagejpeg($img, "$assets/photo-progressive.jpg", 85);
imageinterlace($img, false);
imagegif($img, "$assets/photo.gif");
imagebmp($img, "$assets/photo.bmp");
imagewebp($img, "$assets/photo.webp", 85);
$tile = imagecreatetruecolor(16, 16);
imagefill($tile, 0, 0, imagecolorallocate($tile, 230, 240, 255));
imagefilledrectangle($tile, 0, 0, 7, 7, imagecolorallocate($tile, 60, 120, 200));
imagefilledrectangle($tile, 8, 8, 15, 15, imagecolorallocate($tile, 60, 120, 200));
imagepng($tile, "$assets/tile.png");

file_put_contents("$assets/shapes.svg", <<<'SVG'
<svg xmlns="http://www.w3.org/2000/svg" xmlns:xlink="http://www.w3.org/1999/xlink" width="200" height="120" viewBox="0 0 200 120">
  <defs>
    <linearGradient id="g" x1="0" y1="0" x2="1" y2="0"><stop offset="0" stop-color="#36c"/><stop offset="1" stop-color="#c63"/></linearGradient>
    <rect id="r" width="20" height="20" fill="green"/>
  </defs>
  <rect x="5" y="5" width="60" height="40" fill="url(#g)" stroke="#000" stroke-width="2"/>
  <circle cx="100" cy="25" r="20" fill="orange" stroke="navy" stroke-dasharray="4 2"/>
  <ellipse cx="160" cy="25" rx="30" ry="15" fill="none" stroke="purple" stroke-width="3"/>
  <line x1="5" y1="60" x2="195" y2="60" stroke="red" stroke-linecap="round" stroke-width="4"/>
  <polyline points="5,110 30,70 55,110 80,70" fill="none" stroke="black"/>
  <polygon points="100,70 130,110 70,110" fill="#9c9" fill-opacity="0.6"/>
  <path d="M140 70 C 150 60, 180 60, 190 80 S 170 115, 150 110 Q 140 100 140 70 Z" fill="#fc0" stroke="#000"/>
  <g transform="translate(150 90) rotate(15) scale(0.8)"><use xlink:href="#r"/><use xlink:href="#r" x="25" opacity="0.5"/></g>
  <text x="5" y="118" font-family="Helvetica" font-size="8" fill="#333">SVG text</text>
</svg>
SVG);

// Arimo-Regular.ttf and Arimo-Bold.ttf in fonts/ aren't generated
@mkdir("$dir/css", 0777, true);
file_put_contents("$dir/css/imported.css", ".imported { color: #c00; border: 1px solid #c00; }\n@import url(\"nested.css\");\n");
file_put_contents("$dir/css/nested.css", ".nested { color: #0a0; }\n");
file_put_contents("$dir/css/linked.css", "@import url(\"imported.css\");\nbody { font-family: Courier; }\n.linked { background: #eef; padding: 4px; }\n");

// ---------------------------------------------------------------------------------------------
// Fixtures: name => [task, body or full document, options]

$lorem = 'Lorem ipsum dolor sit amet, consectetur adipiscing elit, sed do eiusmod tempor incididunt ut labore et dolore magna aliqua. Ut enim ad minim veniam, quis nostrud exercitation ullamco laboris nisi ut aliquip ex ea commodo consequat.';
$para = fn ($n = 1) => str_repeat("<p>$lorem</p>\n", $n);

$f = [];

// M3 canvas
$f['canvas-page-text'] = ['M3 page_text', '<p>Canvas page text and lines added after rendering, on every page.</p>' . $para(30), ['canvas' => [
    ['page_text', 500, 800, 'Page {PAGE_NUM} of {PAGE_COUNT}', 'Helvetica', 9, [0, 0, 0]],
    ['page_line', 40, 790, 555, 790, [0.5, 0.5, 0.5], 0.5],
]]];

// M4 fonts
$f['font-core14'] = ['M4 AFM', implode("\n", array_map(fn ($fam) => "<p style=\"font-family: $fam\">$fam: The quick brown fox — “quotes” €100 ½ café</p><p style=\"font-family: $fam; font-weight: bold\">$fam bold</p><p style=\"font-family: $fam; font-style: italic\">$fam italic</p><p style=\"font-family: $fam; font-weight: bold; font-style: italic\">$fam bold italic</p>", ['Helvetica', 'Times', 'Courier', 'Arial', 'serif', 'sans-serif', 'monospace'])) . '<p style="font-family: Symbol">abgd</p><p style="font-family: ZapfDingbats">abcd</p>'];
$f['font-dejavu-unicode'] = ['M4 TTF', '<p style="font-family: DejaVu Sans">Ąćęłńóśźż ÀÉÎÕÜ Ωμέγα Привет עברית العربية ✓ ✗ ★ → ∑ ∞</p><p style="font-family: DejaVu Serif; font-weight: bold">Serif bold Ωμέγα</p><p style="font-family: DejaVu Sans Mono">Mono 0123456789 {}[]</p>'];
$f['font-dejavu-full'] = ['M3 Unicode TTF embedded whole', $f['font-dejavu-unicode'][1], ['isFontSubsettingEnabled' => false]];
$f['font-fallback'] = ['M4 mapTextToFonts', '<p style="font-family: Helvetica, DejaVu Sans">Helvetica with fallback: abc ★ ω def → ghi</p><p style="font-family: Times">Core font without fallback: ★ ω</p>'];
$f['font-face-ttf'] = ['M4 @font-face', '<style>@font-face { font-family: "ArimoLocal"; src: url("fonts/Arimo-Regular.ttf"); } @font-face { font-family: "ArimoLocal"; font-weight: bold; src: url("fonts/Arimo-Bold.ttf"); } body { font-family: ArimoLocal; }</style><p>Arimo regular text, 0123456789.</p><p><b>Arimo bold text</b></p><p><i>Arimo synthetic italic?</i></p>'];
$f['font-face-ttf-subset'] = ['M4 subsetting', $f['font-face-ttf'][1], ['isFontSubsettingEnabled' => true]];
$f['font-sizes'] = ['M4 text width/height', implode('', array_map(fn ($s) => "<div style=\"font-size: {$s}pt; line-height: normal\">Size $s pt Ágj</div>", [6, 7.5, 9, 10.5, 12, 14, 18, 24, 36]))];

// M5 HTML
$f['html-implied-elements'] = ['M5 HTML5 parsing', ['doc' => "Text before any element\n<p>Paragraph<p>Unclosed paragraph<ul><li>one<li>two</ul><table><tr><td>cell without tbody</td></tr></table>"]];
$f['html-entities'] = ['M5 HTML5 parsing', '<p>&amp; &lt; &gt; &quot; &apos; &nbsp;|&nbsp;&nbsp;| &copy; &reg; &trade; &euro; &hellip; &mdash; &ndash; &#8364; &#x20AC; &notanentity; &amp</p>'];
$f['html-whitespace'] = ['M5 HTML5 parsing', "<div>  leading   and   trailing  </div>\n<div><span>a</span> <span>b</span>\n\n<span>c</span></div>\n<pre>  pre\n    formatted\ttab</pre>"];
$f['html-comments-scripts'] = ['M5 preprocessing', '<!-- comment --><p>Visible</p><script>document.write("x")</script><noscript>noscript text</noscript><template><p>template</p></template><p>After</p>'];
$f['html-base-href'] = ['M5 preprocessing', ['doc' => '<!DOCTYPE html><html><head><base href="assets/"><title>Base href</title></head><body><img src="rgb8.png"></body></html>']];
$f['html-title-meta'] = ['M5 preprocessing', ['doc' => '<!DOCTYPE html><html><head><title>Document title</title><meta name="author" content="Fixture Author"><meta name="subject" content="Subject"><meta name="keywords" content="a, b"><meta name="description" content="Description"></head><body><p>Info</p></body></html>']];
$f['html-meta-charset'] = ['M5 encoding', ['doc' => "<!DOCTYPE html><html><head><meta charset=\"iso-8859-1\"></head><body><p>Caf\xe9 na\xefve \xa3 \xb5</p></body></html>"]];
$f['html-bom'] = ['M5 encoding', ['doc' => "\xEF\xBB\xBF<!DOCTYPE html><html><body><p>UTF-8 with BOM: café</p></body></html>"]];
$f['html-xhtml'] = ['M5 XHTML', ['doc' => '<?xml version="1.0" encoding="UTF-8"?>' . "\n" . '<!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Strict//EN" "http://www.w3.org/TR/xhtml1/DTD/xhtml1-strict.dtd"><html xmlns="http://www.w3.org/1999/xhtml"><head><title>X</title></head><body><p>XHTML <br/> document</p></body></html>']];
$f['html4-parser'] = ['M5 HTML4 path', ['doc' => "<html><body><p>Parsed by libxml<p>unclosed<table><tr><td>cell</table></body></html>"], ['isHtml5ParserEnabled' => false]];

// M6 CSS parsing
$f['css-import-link'] = ['M6 @import', ['doc' => '<!DOCTYPE html><html><head><link rel="stylesheet" href="css/linked.css"><style>@import "css/imported.css";</style></head><body><p class="linked">Linked stylesheet</p><p class="imported">Imported</p><p class="nested">Nested import</p></body></html>']];
$f['css-media'] = ['M6 @media', '<style>@media print { .p { color: red; } } @media screen { .s { color: blue; } } @media all and (min-width: 100px) { .q { font-weight: bold; } } @media (orientation: portrait) { .o { text-decoration: underline; } }</style><p class="p">print</p><p class="s">screen</p><p class="q">query</p><p class="o">orientation</p><style media="print">.m { color: green; }</style><p class="m">style media</p>'];
$f['css-page-rules'] = ['M6 @page', '<style>@page { margin: 2cm 1cm; } @page :first { margin-top: 4cm; } @page :left { margin-left: 3cm; } @page :right { margin-right: 3cm; }</style>' . $para(25)];
$f['css-specificity'] = ['M6 specificity', '<style>p { color: red; } .c { color: green; } #i { color: blue; } p.c { color: purple; } .x { color: orange !important; } #j { color: navy; } div > p.c.d { color: teal; }</style><p class="c">class</p><p id="i" class="c">id</p><p id="j" class="x">important beats id</p><div><p class="c d">two classes</p></div><p class="c" style="color: maroon">inline</p><p class="x" style="color: maroon">important beats inline</p>'];
$f['css-var-calc'] = ['M6 var() calc()', '<style>:root { --main: #369; --pad: 6px; --w: 50%; } .a { color: var(--main); padding: var(--pad); border: 1px solid var(--missing, #c00); } .b { width: calc(var(--w) - 20px); background: #eee; } .c { margin-left: calc(1em + 10pt); } .d { --main: green; color: var(--main); } .e { width: min(200px, 50%); background: #def; } .f { width: max(100px, 10%); background: #fed; } .g { width: clamp(50px, 30%, 150px); background: #efe; } .h { --x: var(--y); --y: var(--x); color: var(--x, purple); }</style><div class="a">var</div><div class="b">calc width</div><div class="c">calc margin</div><div class="d">local var</div><div class="e">min</div><div class="f">max</div><div class="g">clamp</div><div class="h">cycle</div>'];
$f['css-invalid'] = ['M6 tolerance', '<style>p { color: ; font-size: 12pt } .a { colour: red; color: green } .b { color: red; ; ; color: blue } .c { width: 10furlongs; background: #eee } } .d { color: purple } @unknown { .e { color: red } } .f { color: red /* unclosed comment</style><p class="a">a</p><p class="b">b</p><p class="c">c</p><p class="d">d</p><p class="e">e</p><p class="f">f</p>'];

// M7 styles
$f['style-units'] = ['M7 lengths', '<style>div { background: #def; margin: 2px 0; height: 10px; } html { font-size: 10pt; }</style>' . implode('', array_map(fn ($u) => "<div style=\"width: $u\"></div><span style=\"font-size:7pt\">$u</span>", ['100px', '72pt', '1in', '2.54cm', '25.4mm', '6pc', '10em', '10rem', '10ex', '10ch', '50%', '20vw', '10vh', '0', '-5px']))];
$f['style-colors'] = ['M7 colours', implode('', array_map(fn ($c) => "<div style=\"background: $c; height: 8px; margin: 1px\"></div><span style=\"font-size: 7pt; color: $c\">$c</span>", ['red', 'rebeccapurple', '#f80', '#ff8800', '#ff880080', 'rgb(10, 20, 30)', 'rgb(10%, 50%, 90%)', 'rgba(255, 0, 0, 0.5)', 'rgb(0 128 255 / 50%)', 'hsl(120, 100%, 25%)', 'hsla(240, 100%, 50%, 0.3)', 'cmyk(0.1, 0.2, 0.3, 0.4)', 'transparent', 'currentcolor', 'notacolor', '#12']))];
$f['style-inherit'] = ['M7 cascade', '<style>.p { color: #369; border: 2px solid #c00; font-size: 14pt; } .i { border: inherit; } .n { color: initial; } .u { color: unset; border: unset; } .all { all: initial; }</style><div class="p">parent<div class="i">inherit border</div><div class="n">initial colour</div><div class="u">unset</div><div class="all">all initial</div></div>'];
$f['style-shorthands'] = ['M7 shorthands', '<style>div { margin: 4px; }</style><div style="border: 3px dashed #c00; padding: 2px 4px 6px 8px">border + padding</div><div style="border-width: 1px 2px 3px 4px; border-style: solid dotted double dashed; border-color: red green blue orange">sides</div><div style="font: italic bold 12pt/18pt Times, serif">font shorthand</div><div style="background: #eee url(assets/tile.png) repeat-x 10px 50%">background shorthand</div><div style="margin: 0 auto; width: 50%; border-top: 2px solid">auto margins</div><div style="list-style: square inside"><ul style="list-style: circle outside"><li>list</li></ul></div>'];
$f['style-selectors-attr'] = ['M7 selectors', '<style>[title] { color: red; } [data-x="a"] { color: green; } [class~="w"] { font-weight: bold; } [lang|="en"] { color: blue; } [href^="https"] { color: purple; } [href$=".pdf"] { color: orange; } [href*="mid"] { text-decoration: underline; }</style><p title="t">title</p><p data-x="a">data-x</p><p class="v w">word</p><p lang="en-GB">lang</p><a href="https://x">https</a> <a href="/f.pdf">pdf</a> <a href="/a/mid/b">mid</a>'];
$f['style-selectors-combinators'] = ['M7 selectors', '<style>div p { color: red; } div > p { font-weight: bold; } h3 + p { color: green; } h3 ~ p { font-style: italic; } * { margin: 2px 0; } .a .b .c { color: blue; }</style><div><p>child</p><section><p>descendant</p></section><h3>H</h3><p>adjacent</p><p>general sibling</p></div><div class="a"><div class="b"><span class="c">deep</span></div></div>'];
$f['style-selectors-structural'] = ['M7 selectors', '<style>li:first-child { color: red; } li:last-child { color: blue; } li:nth-child(2n) { background: #eee; } li:nth-child(3n+1) { font-weight: bold; } li:nth-last-child(2) { text-decoration: underline; } li:nth-of-type(4) { font-style: italic; } span:first-of-type { color: green; } span:last-of-type { color: orange; } span:only-of-type { color: purple; } em:only-child { color: teal; } p:empty { height: 10px; background: #fcc; } :root { background: #ffe; } li:not(.x) { padding-left: 4px; } a:link { color: navy; } input:checked + label { color: red; } input:disabled { border: 2px solid gray; }</style><ul>' . implode('', array_map(fn ($i) => "<li class=\"" . ($i % 2 ? 'x' : '') . "\">item $i</li>", range(1, 7))) . '</ul><p><span>s1</span><span>s2</span><b><span>only</span></b></p><p><em>only child</em></p><p></p><a href="#">link</a><input type="checkbox" checked><label>checked</label><input type="text" disabled value="disabled">'];
$f['style-pseudo-elements'] = ['M7 selectors', '<style>.q::before { content: "\201C"; color: red; } .q::after { content: "\201D"; } .n:before { content: "Note: "; font-weight: bold; } .e::after { content: ""; display: block; height: 4px; background: #c00; } p::first-line { color: blue; } p::first-letter { font-size: 200%; }</style><div class="q">quoted</div><div class="n">old syntax</div><div class="e">empty content block</div><p>' . $lorem . '</p>'];
$f['style-legacy-attributes'] = ['M7 attribute translator', '<body bgcolor="#ffffee" text="#333333" link="#0000cc"><table border="2" cellpadding="6" cellspacing="3" width="80%" align="center" bgcolor="#eeeeff"><tr valign="top" bgcolor="#ddeeff"><td width="30%" align="right" nowrap>right</td><td height="40" valign="bottom">bottom</td></tr></table><p align="center"><font color="red" size="5" face="Courier">font tag</font> <font size="-1">smaller</font></p><img src="assets/rgb8.png" width="80" height="20" border="1" hspace="10" vspace="5" align="right"><hr size="4" width="50%" noshade color="#c00"><a href="#x">link colour</a><center>center tag</center><ol type="a" start="3"><li>c</li></ol><ul type="square"><li>square</li></ul></body>'];
$f['style-fonts'] = ['M7 used values', '<style>p { margin: 2px; }</style>' . implode('', array_map(fn ($s) => "<p style=\"$s\">$s</p>", ['font-size: xx-small', 'font-size: x-small', 'font-size: small', 'font-size: medium', 'font-size: large', 'font-size: x-large', 'font-size: xx-large', 'font-size: smaller', 'font-size: larger', 'font-weight: 100', 'font-weight: 600', 'font-weight: bolder', 'font-weight: lighter', 'font-variant: small-caps', 'font-style: oblique', 'line-height: 2', 'line-height: 150%', 'line-height: 30px', 'line-height: normal']))];

// M8 frame tree
$f['frame-anonymous-boxes'] = ['M8 construction', '<div>text before block<p>block</p>text after block <span>inline <div>block inside inline</div> after</span></div><span style="display: block">display block span</span><div style="display: inline">inline div</div> <div style="display: inline-block; border: 1px solid">inline-block</div>'];
$f['frame-table-fixup'] = ['M8 table fix-up', '<div style="display: table; border: 1px solid"><div style="display: table-cell; border: 1px solid red">cell without row</div><div style="display: table-cell">second</div></div><table border="1"><td>td without tr</td><tr><td>a</td></tr><caption>caption late</caption></table>'];
// A display: table-row outside any table makes dompdf throw "Parent table not found for table cell"; the port must throw too (no fixture, as the harness needs a PDF)
$f['frame-counters'] = ['M8 generated content', '<style>body { counter-reset: h; } h3 { counter-increment: h; counter-reset: s; } h3::before { content: counter(h) ". "; } h4 { counter-increment: s; } h4::before { content: counter(h) "." counter(s, lower-roman) " "; } ol.n { counter-reset: item; list-style: none; } ol.n li { counter-increment: item; } ol.n li::before { content: counters(item, ".") " "; }</style><h3>One</h3><h4>a</h4><h4>b</h4><h3>Two</h3><h4>c</h4><ol class="n"><li>x<ol class="n"><li>y</li><li>z</li></ol></li><li>w</li></ol>'];
$f['frame-quotes-attr'] = ['M8 generated content', '<style>q { quotes: "«" "»" "‹" "›"; } a::after { content: " (" attr(href) ")"; } .t::before { content: attr(data-label) ": "; } .o::before { content: open-quote; } .o::after { content: close-quote; }</style><p><q>outer <q>inner</q> outer</q></p><a href="https://example.com">link</a><p class="t" data-label="Label">text</p><p class="o">quotes from content</p>'];
$f['frame-lists'] = ['M8 lists', '<ul><li>disc<ul><li>circle<ul><li>square</li></ul></li></ul></li></ul><ol><li>one</li><li>two<ol type="i"><li>roman</li></ol></li></ol><ol start="5" reversed><li>five</li><li>four</li></ol><ul style="list-style-position: inside"><li>inside ' . $lorem . '</li></ul><ul style="list-style-image: url(assets/gray1.png)"><li>image marker</li></ul><li>orphan li</li>'];
$f['frame-list-types'] = ['M8 lists', implode('', array_map(fn ($t) => "<ol style=\"list-style-type: $t\" start=\"9\"><li>$t</li><li>next</li></ol>", ['decimal', 'decimal-leading-zero', 'lower-roman', 'upper-roman', 'lower-alpha', 'upper-alpha', 'lower-latin', 'upper-latin', 'lower-greek', 'armenian', 'georgian', 'hebrew', 'cjk-ideographic', 'none', 'disc', 'circle', 'square']))];
$f['frame-whitespace'] = ['M8 white-space', '<style>div { width: 200px; border: 1px solid; margin: 2px; font-family: Courier; }</style>' . implode('', array_map(fn ($w) => "<div style=\"white-space: $w\">$w:   several   spaces\nand a newline and a long line that should wrap somewhere around here</div>", ['normal', 'pre', 'nowrap', 'pre-wrap', 'pre-line', 'break-spaces']))];

// M9 block and inline
$f['layout-block-widths'] = ['M9 block', '<style>div { background: #def; margin-bottom: 4px; border: 1px solid #369; }</style><div style="width: 300px">fixed</div><div style="width: 50%; margin-left: auto">auto left</div><div style="width: 200px; margin: 0 auto">centred</div><div style="min-width: 400px; width: 100px">min-width</div><div style="max-width: 150px">max-width</div><div style="height: 30px; min-height: 50px">min-height</div><div style="height: 80px; max-height: 20px; overflow: hidden">max-height</div><div style="box-sizing: border-box; width: 200px; padding: 20px; border-width: 10px">border-box</div><div style="width: 200px; padding: 20px; border-width: 10px">content-box</div><div style="margin: -10px 20px 0 -5px">negative margins</div>'];
$f['layout-margin-collapse'] = ['M9 block', '<style>p { margin: 20px 0; background: #eef; } .z { margin: 0; }</style><p>first</p><p>siblings collapse</p><div style="margin-top: 30px"><p>parent and first child</p></div><div style="padding-top: 1px"><p>padding blocks collapse</p></div><div style="margin: 10px 0"></div><p style="margin-top: -5px">negative</p><div class="z" style="border-top: 1px solid"><p>border blocks</p></div>'];
$f['layout-line-height'] = ['M9 line boxes', '<style>p { margin: 0 0 4px; background: #eee; }</style><p style="line-height: 1">1 ' . $lorem . '</p><p style="line-height: 2">2 ' . $lorem . '</p><p style="line-height: 8pt; font-size: 12pt">8pt ' . $lorem . '</p><p>mixed <span style="font-size: 24pt">big</span> <span style="font-size: 6pt">small</span> <span style="line-height: 40px">tall line-height</span></p>'];
$f['layout-vertical-align'] = ['M9 line boxes', '<p style="font-size: 14pt; background: #eee">x' . implode(' ', array_map(fn ($v) => "<span style=\"vertical-align: $v; font-size: 8pt; background: #fcc\">$v</span>", ['baseline', 'sub', 'super', 'top', 'text-top', 'middle', 'bottom', 'text-bottom', '5px', '-30%'])) . ' <img src="assets/rgb8.png" style="vertical-align: middle"> <img src="assets/rgb8.png"> x<sub>2</sub> x<sup>2</sup></p>'];
$f['layout-text-breaking'] = ['M9 text breaking', '<style>div { width: 120px; border: 1px solid; margin: 3px; }</style><div>Supercalifragilisticexpialidocious overflowing word</div><div style="word-break: break-all">break-all Supercalifragilisticexpialidocious</div><div style="overflow-wrap: break-word">overflow-wrap Supercalifragilisticexpialidocious</div><div style="word-wrap: anywhere">anywhere Supercalifragilisticexpialidocious</div><div>Soft hy&shy;phen&shy;ation in&shy;side words that wrap</div><div>hyphen-ated-words-that-are-long and/slashes/in/a/long/path</div><div>non&nbsp;breaking&nbsp;spaces&nbsp;keep&nbsp;together</div><div style="width: 40px">日本語のテキスト</div>'];
$f['layout-text-spacing'] = ['M9 text breaking', '<p style="text-transform: uppercase">uppercase ß ǆ</p><p style="text-transform: lowercase">LOWERCASE</p><p style="text-transform: capitalize">capitalize each word-here</p><p style="letter-spacing: 3px">letter spacing</p><p style="letter-spacing: -0.5px">tight letter spacing</p><p style="word-spacing: 12px">word spacing here</p><p style="text-indent: 40px">' . $lorem . '</p><p style="text-indent: -20px; padding-left: 20px">' . $lorem . '</p>'];
$f['layout-text-align'] = ['M9 text-align', implode('', array_map(fn ($a) => "<p style=\"text-align: $a; width: 300px; border: 1px solid\">$a: $lorem</p>", ['left', 'right', 'center', 'justify', 'start', 'end'])) . '<p style="text-align: justify; width: 300px">Justify with <b>bold</b> <span style="font-size: 16pt">mixed</span> sizes and a last line</p>'];
$f['layout-inline-block'] = ['M9 inline-block', '<style>.ib { display: inline-block; border: 1px solid #c00; padding: 4px; margin: 2px; vertical-align: top; }</style><div><span class="ib" style="width: 100px">fixed width</span><span class="ib">shrink to fit</span><span class="ib">' . $lorem . '</span></div><div>text <span class="ib" style="height: 40px">tall</span> baseline <span class="ib" style="vertical-align: baseline">baseline</span> text</div><div><button>Button</button> <span class="ib" style="width: 50%">half</span></div>'];
$f['layout-inline-images'] = ['M9 images in lines', '<p style="width: 300px; border: 1px solid">Text <img src="assets/rgb8.png"> with images <img src="assets/palette8.png" width="80"> flowing <img src="assets/rgba8.png" style="height: 40px"> across lines and wrapping when the line is full <img src="assets/gray8.png"></p>'];
$f['layout-inline-borders'] = ['M9 line boxes', '<p style="width: 250px; line-height: 1.6">Inline <span style="border: 1px solid red; padding: 2px 6px; background: #fee; margin: 0 4px">spans with borders and padding that wrap across lines in the paragraph</span> after</p>'];

// M10 floats, positioning
$f['float-basic'] = ['M10 floats', '<div style="float: left; width: 100px; height: 60px; background: #fcc; margin: 0 8px 4px 0">left</div><div style="float: right; width: 80px; height: 100px; background: #cfc; margin-left: 8px">right</div>' . $para(2) . '<img src="assets/rgb8.png" style="float: right; width: 60px">' . $para(1)];
$f['float-clear'] = ['M10 floats', '<style>.f { float: left; width: 60px; height: 40px; background: #ccf; margin: 2px; }</style><div class="f">1</div><div class="f" style="height: 70px">2</div><div class="f">3</div><p style="clear: left">cleared left</p><div class="f">4</div><div class="f" style="float: right">5</div><p style="clear: both">cleared both</p><div style="overflow: hidden; border: 1px solid"><div class="f">in BFC</div>contains floats</div><div class="f" style="width: 500px">wide float drops</div><div class="f" style="width: 500px">second wide</div>'];
$f['position'] = ['M10 positioning', '<div style="position: relative; height: 150px; border: 1px solid; margin: 10px">relative container<div style="position: absolute; top: 10px; right: 10px; width: 80px; background: #fcc">abs top right</div><div style="position: absolute; bottom: 0; left: 20%; background: #cfc">abs bottom</div><span style="position: relative; top: 10px; left: 20px; background: #ccf">relative span</span></div><div style="position: absolute; top: 300px; left: 300px; width: 100px; height: 50px; background: #ffc">page absolute</div><div style="position: fixed; bottom: 10px; right: 10px; background: #eee">fixed</div>' . $para(2)];
$f['position-zindex'] = ['M10 z-index', '<div style="position: relative; height: 120px"><div style="position: absolute; top: 0; left: 0; width: 100px; height: 100px; background: red; z-index: 3">3</div><div style="position: absolute; top: 20px; left: 20px; width: 100px; height: 100px; background: green; z-index: 1">1</div><div style="position: absolute; top: 40px; left: 40px; width: 100px; height: 100px; background: blue; z-index: 2">2</div><div style="position: absolute; top: 60px; left: 60px; width: 100px; height: 100px; background: yellow; z-index: -1">-1</div></div>'];
$f['overflow-visibility'] = ['M10 overflow', '<div style="width: 150px; height: 40px; overflow: hidden; border: 1px solid">' . $lorem . '</div><div style="width: 150px; height: 40px; overflow: visible; border: 1px solid; margin-bottom: 60px">' . $lorem . '</div><div style="width: 150px; height: 40px; overflow: hidden; border-radius: 10px; background: #fcc">' . $lorem . '</div><p>visible <span style="visibility: hidden">hidden</span> after</p><p>shown <span style="display: none">none</span> after</p><div style="display: none"><p>hidden block</p></div>'];

// M11 tables
$f['table-spans'] = ['M11 cellmap', '<table border="1" style="border-collapse: collapse"><tr><td rowspan="3">r3</td><td colspan="2">c2</td><td>a</td></tr><tr><td>b</td><td rowspan="2" colspan="2">r2c2</td></tr><tr><td>c</td></tr><tr><td colspan="4">full row</td></tr><tr><td colspan="9">too many cols</td></tr></table>'];
$f['table-widths'] = ['M11 column widths', '<style>table { margin-bottom: 6px; } td { border: 1px solid; }</style><table><tr><td>auto</td><td>' . $lorem . '</td></tr></table><table style="width: 100%"><tr><td style="width: 30%">30%</td><td>rest</td><td style="width: 80px">80px</td></tr></table><table style="width: 300px; table-layout: fixed"><tr><td style="width: 50px">fixed 50</td><td>' . $lorem . '</td></tr></table><table style="width: 200px"><tr><td>Supercalifragilisticexpialidocious</td><td>min width wins</td></tr></table><table style="width: 100%"><col style="width: 100px"><col><tr><td>col 100</td><td>col auto</td></tr></table><table><tr><td style="min-width: 100px">min</td><td style="max-width: 50px">max ' . $lorem . '</td></tr></table>'];
$f['table-vertical-align'] = ['M11 rows', '<table border="1" style="height: 120px"><tr>' . implode('', array_map(fn ($v) => "<td style=\"vertical-align: $v; height: 100px\">$v</td>", ['top', 'middle', 'bottom', 'baseline'])) . '<td>' . $lorem . '</td></tr><tr><td></td><td style="empty-cells: hide; border: 2px solid red"></td><td style="height: 5px">short</td></tr></table>'];
$f['table-border-collapse'] = ['M11 borders', '<table style="border-collapse: collapse; border: 4px solid black"><tr><td style="border: 2px solid red; padding: 6px">2 red</td><td style="border: 6px double blue">6 double blue</td><td style="border: 1px dashed green">1 dashed</td></tr><tr style="border: 3px solid orange"><td>row border</td><td style="border: none">none</td><td style="border: hidden">hidden</td></tr></table><table style="border-collapse: separate; border-spacing: 8px 4px; border: 2px solid"><tr><td style="border: 1px solid red; background: #fee">separate</td><td style="border: 1px solid">spacing</td></tr></table><table cellspacing="0" style="border: 1px solid"><tr><td style="border: 1px solid">cellspacing 0</td></tr></table>'];
$f['table-caption-groups'] = ['M11 captions and groups', '<table border="1" style="width: 100%"><caption>Caption on top</caption><thead><tr><th>Head A</th><th>Head B</th></tr></thead><tfoot><tr><td>Foot A</td><td>Foot B</td></tr></tfoot><tbody>' . implode('', array_map(fn ($i) => "<tr><td>Row $i</td><td>$lorem</td></tr>", range(1, 30))) . '</tbody></table><table border="1"><caption style="caption-side: bottom">Caption at bottom</caption><tr><td>x</td></tr></table>'];
$f['table-nested'] = ['M11 cellmap', '<table border="1" style="width: 100%"><tr><td>outer<table border="1" style="width: 100%"><tr><td>inner 1</td><td>inner 2</td></tr></table></td><td style="width: 30%"><table border="1"><tr><th>th</th></tr><tr><td>td</td></tr></table></td></tr></table>'];

// M12 pagination
$f['page-size-keywords'] = ['M12 page boxes', '<style>@page { size: A5 landscape; margin: 1cm; }</style>' . $para(4)];
$f['page-size-lengths'] = ['M12 page boxes', '<style>@page { size: 100mm 150mm; margin: 5mm; }</style>' . $para(3)];
$f['page-paper-option'] = ['M12 page boxes', $para(3), ['paper' => ['letter', 'landscape']]];
$f['page-breaks'] = ['M12 breaks', '<p>Before break</p><div style="page-break-after: always">after always</div><p>New page</p><h2 style="page-break-before: always">before always</h2><div style="page-break-inside: avoid; border: 1px solid">' . $para(3) . '</div>' . $para(8) . '<div style="break-before: page">break-before page</div><p style="page-break-before: avoid">avoid</p>'];
$f['page-orphans-widows'] = ['M12 breaks', '<style>p { orphans: 3; widows: 3; }</style><div style="height: 650px; background: #eee">spacer</div>' . $para(3)];
$f['page-fixed-header-footer'] = ['M12 fixed', '<style>@page { margin: 3cm 1cm; } .h { position: fixed; top: -2cm; left: 0; right: 0; height: 1cm; border-bottom: 1px solid; } .f { position: fixed; bottom: -2cm; left: 0; right: 0; height: 1cm; text-align: center; } .f::after { content: "Page " counter(page) " of " counter(pages); }</style><div class="h">Header</div><div class="f"></div>' . $para(20)];
$f['page-long-table'] = ['M12 breaks', '<table border="1" style="width: 100%; border-collapse: collapse"><thead><tr><th>#</th><th>Item</th><th>Qty</th></tr></thead><tbody>' . implode('', array_map(fn ($i) => "<tr><td>$i</td><td>Item number $i with a description</td><td style=\"text-align: right\">" . ($i * 3) . '</td></tr>', range(1, 120))) . '</tbody></table>'];
$f['page-long-table-nested'] = ['M12 breaks', '<style>table { border-collapse: collapse; } td { border: 1px solid #000; }</style><table><tbody>' . implode('', array_map(fn ($i) => $i % 15 === 0 ? "<tr><td>n</td><td><table><tr><td>in</td><td>$i</td></tr></table></td><td>x</td><td>y</td></tr>" : '<tr>' . implode('', array_map(fn ($j) => "<td>r$i c$j " . str_repeat('text ', ($i * 7 + $j) % 5) . '</td>', range(0, 3))) . '</tr>', range(0, 139))) . '</tbody></table>'];

// M13 rendering
$f['render-backgrounds'] = ['M13 backgrounds', '<style>div { height: 60px; border: 1px solid; margin: 3px; }</style>' . implode('', array_map(fn ($b) => "<div style=\"background: $b\"><small>$b</small></div>", ['#fcc', 'url(assets/tile.png)', 'url(assets/tile.png) repeat-x', 'url(assets/tile.png) repeat-y 50% 0', 'url(assets/tile.png) no-repeat center', 'url(assets/tile.png) no-repeat right 10px bottom 5px', 'url(assets/rgb8.png) no-repeat 0 0 / cover', 'url(assets/rgb8.png) no-repeat 0 0 / contain', 'url(assets/rgb8.png) 0 0 / 50px 20px', 'url(assets/rgba8.png) #ccf', 'url(assets/photo.jpg) fixed'])) . '<div style="background-color: #cfc; background-clip: content-box; padding: 10px">content-box clip</div>'];
$f['render-borders'] = ['M13 borders', '<style>div { margin: 6px; padding: 6px; }</style>' . implode('', array_map(fn ($s) => "<div style=\"border: 6px $s #369\">$s</div>", ['solid', 'dashed', 'dotted', 'double', 'groove', 'ridge', 'inset', 'outset', 'none', 'hidden'])) . '<div style="border-top: 2px solid red; border-right: 4px dashed green; border-bottom: 6px dotted blue; border-left: 8px double orange">mixed sides</div><div style="border: 1px solid; border-color: transparent red">transparent sides</div>'];
$f['render-border-radius'] = ['M13 borders', '<style>div { margin: 6px; padding: 10px; width: 200px; }</style><div style="border: 2px solid; border-radius: 10px">10px</div><div style="border: 4px dashed #c00; border-radius: 20px 5px">20 5</div><div style="background: #ccf; border-radius: 50%">50% ellipse</div><div style="border: 3px solid; border-radius: 10px 20px 30px 40px / 5px 10px 15px 20px">elliptical</div><div style="border-top: 4px solid red; border-left: 8px solid blue; border-radius: 15px">mixed widths</div><div style="background: url(assets/tile.png); border-radius: 15px; height: 40px"></div><img src="assets/rgb8.png" style="border-radius: 10px; width: 120px">'];
$f['render-outline'] = ['M13 borders', '<div style="outline: 3px solid red; margin: 10px; padding: 5px">outline</div><div style="outline: 2px dashed blue; outline-offset: 4px; margin: 10px">offset</div><span style="outline: 1px dotted green">inline outline</span>'];
$f['render-text-decoration'] = ['M13 text', '<p style="text-decoration: underline">underline gjpq</p><p style="text-decoration: overline">overline</p><p style="text-decoration: line-through">line-through</p><p style="text-decoration: underline overline line-through; color: #c00">all three</p><p><u>u tag</u> <s>s tag</s> <del>del</del> <ins>ins</ins> <a href="https://example.com">link underline</a></p><p style="text-decoration: underline"><span style="font-size: 20pt">big</span> and <span style="color: green">green</span></p>'];
$f['render-opacity'] = ['M13 opacity', '<div style="background: red; opacity: 0.5; padding: 10px">50% opacity</div><div style="opacity: 0.3"><p>nested <span style="opacity: 0.5">twice</span></p><img src="assets/rgb8.png"></div><p style="color: rgba(0, 0, 255, 0.4)">rgba text</p>'];
$f['render-transform'] = ['M13 transform', '<style>div { width: 100px; height: 40px; background: #ccf; margin: 30px; border: 1px solid; }</style><div style="transform: rotate(15deg)">rotate</div><div style="transform: scale(1.5, 0.5)">scale</div><div style="transform: translate(20px, -10px)">translate</div><div style="transform: skewX(20deg)">skew</div><div style="transform: rotate(-30deg); transform-origin: 0 0">origin</div><div style="transform: matrix(1, 0.2, -0.2, 1, 10, 0)">matrix</div><div style="transform: rotate(90deg) translateX(20px)">chain</div>'];
$f['render-links'] = ['M13 links', '<p><a href="https://example.com/page?a=1&amp;b=2">external</a> <a href="mailto:a@example.com">mailto</a> <a href="#target">internal</a> <a name="named">named anchor</a> <a href="https://example.com/wrapping">a link that wraps across several lines in a narrow container to test link rectangles</a></p>' . $para(25) . '<h2 id="target">Target</h2><a href="#named">back to named</a>'];
$f['render-form-controls'] = ['M13 forms', '<form><p><input type="text" value="text input"> <input type="password" value="secret"> <input type="checkbox"> <input type="checkbox" checked> <input type="radio" name="r"> <input type="radio" name="r" checked></p><p><input type="submit" value="Submit"> <button>Button</button> <select><option>one</option><option selected>two</option></select></p><textarea rows="3" cols="30">Textarea content</textarea></form>'];
$f['render-hr-broken-image'] = ['M13 misc', '<hr><hr style="border: none; border-top: 2px dashed red"><hr style="height: 5px; background: #369; border: 0"><p>Broken image: <img src="assets/missing.png" alt="alt text"> and <img src="assets/missing.png" width="50" height="30"> <img src="data:image/png;base64,AAAA"></p>'];
$f['render-list-markers'] = ['M13 list markers', '<ul style="font-size: 18pt; color: #c00"><li>big red disc</li><li style="list-style-type: circle">circle</li><li style="list-style-type: square">square</li></ul><ol style="font-family: Times"><li>Times numbers</li></ol>'];

// M14 images
$f['image-png-types'] = ['M14 PNG', '<style>img { width: 80px; margin: 2px; border: 1px solid #ccc; } div { background: url(assets/tile.png); padding: 4px; }</style><div>' . implode('', array_map(fn ($p) => "<img src=\"assets/$p.png\" title=\"$p\">", ['gray1', 'gray8', 'gray16', 'gray-alpha', 'rgb8', 'rgb16', 'rgba8', 'rgb-interlaced', 'rgb-trns', 'palette4', 'palette8', 'palette8-trns', 'palette2-trns'])) . '</div>'];
$f['image-formats'] = ['M14 formats', '<style>img { width: 90px; margin: 2px; }</style>' . implode('', array_map(fn ($p) => "<img src=\"assets/$p\">", ['photo.jpg', 'photo-gray.jpg', 'photo-progressive.jpg', 'photo.gif', 'photo.bmp', 'photo.webp']))];
$f['image-data-uri'] = ['M14 resolving', '<img src="data:image/png;base64,' . base64_encode(file_get_contents("$assets/rgba8.png")) . '"> <img src="data:image/jpeg;base64,' . base64_encode(file_get_contents("$assets/photo.jpg")) . '"> <img src="data:image/svg+xml;base64,' . base64_encode(file_get_contents("$assets/shapes.svg")) . '" width="100">'];
$f['image-sizing'] = ['M14 sizing', '<img src="assets/rgb8.png"> <img src="assets/rgb8.png" width="80"> <img src="assets/rgb8.png" height="60"> <img src="assets/rgb8.png" style="width: 50%"> <img src="assets/rgb8.png" style="width: 100px; height: 20px"><div style="width: 100px"><img src="assets/photo.jpg" style="max-width: 100%"></div><img src="assets/photo.jpg" style="width: 2in"><img src="assets/rgb8.png" style="min-width: 150px">'];
$f['image-reuse'] = ['M14 cache', str_repeat('<img src="assets/rgba8.png"> <img src="assets/photo.jpg" width="30"> ', 20)];
$f['image-dpi'] = ['M14 sizing', '<img src="assets/photo.jpg"> <img src="assets/rgb8.png">', ['dpi' => 150]];

// M15 SVG
$f['svg-img'] = ['M15 SVG', '<img src="assets/shapes.svg"> <img src="assets/shapes.svg" width="400">'];
$f['svg-background'] = ['M15 SVG', '<div style="width: 400px; height: 130px; background: url(assets/shapes.svg) no-repeat; border: 1px solid"></div><div style="width: 400px; height: 130px; background: url(assets/shapes.svg) 0 0 / 100px 60px; border: 1px solid"></div>'];
$f['svg-inline'] = ['M15 SVG', '<p>Inline svg element:</p><svg width="100" height="50"><rect width="100" height="50" fill="#c00"/><circle cx="50" cy="25" r="20" fill="#fff"/></svg>'];

// M16 options
$f['options-dpi-72'] = ['M16 options', '<p style="width: 200px; border: 1px solid">dpi 72</p><img src="assets/photo.jpg">', ['dpi' => 72]];
$f['options-font-height-ratio'] = ['M16 options', $para(2), ['fontHeightRatio' => 1.0]];
$f['options-default-font'] = ['M16 options', '<p>Default font changed</p><p style="font-family: unknownfont">unknown family</p>', ['defaultFont' => 'helvetica']];
$f['options-media-print'] = ['M16 options', '<style>@media print { p { color: red; } } @media screen { p { color: blue; } }</style><p>media type</p>', ['defaultMediaType' => 'print']];
$f['options-debug-layout'] = ['M16 debug', '<div style="border: 1px solid"><p>debug <b>layout</b> boxes</p><table><tr><td>cell</td></tr></table></div>', ['debugLayout' => true, 'debugLayoutLines' => true, 'debugLayoutBlocks' => true, 'debugLayoutInline' => true, 'debugLayoutPaddingBox' => true]];
$f['options-javascript'] = ['M16 options', '<script type="text/javascript">app.alert("hi");</script><p>embedded JavaScript</p>'];

// ---------------------------------------------------------------------------------------------
// Write

foreach (glob("$dir/*.html") as $old) {
    unlink($old);
}
foreach (glob("$dir/*.json") as $old) {
    unlink($old);
}

$index = "# Fixtures\n\nGenerated by `php fixtures/generate.php` (feature fixtures) and captured from onpay-next templates (`onpay/`). Options for a fixture are in the `.json` file beside it.\n\n## OnPay templates\n\n| Fixture | Template |\n| --- | --- |\n";
$onpay = [
    'invoice' => 'user sale invoice with palette PNG logo (`user.admin.sales.invoice`)',
    'invoice-rgba' => 'user sale invoice with the logo converted to RGBA',
    'invoice-noimg' => 'user sale invoice without logo',
    'invoice-long' => 'user sale invoice with 60 product rows (4 pages)',
    'invoice-10pages' => 'invoice-long with its product rows repeated to 200 (10 pages, derived in generate.php)',
    'invoice-40pages' => 'invoice-long with its product rows repeated to 895 (40 pages, derived in generate.php; the scaling probe for per-page cost)',
    'invoice-manager' => 'manager sale invoice (`manager.admin.sales.invoice`)',
    'ticket' => 'participant ticket with QR code (`user.participant.ticket_pdf`)',
    'commission-invoice-affiliate' => 'affiliate commission invoice',
    'commission-invoice-dropship' => 'dropship commission invoice (in-memory model)',
    'commission-invoice-employee' => 'staff commission invoice (in-memory model)',
    'courier-jtexpress-a6' => 'J&T connote, A6',
    'courier-ninjavan-a4' => 'Ninja Van airway bill, A4',
    'courier-ninjavan-thermal' => 'Ninja Van airway bill, A6 thermal',
    'courier-posmy-a4' => 'Pos Malaysia airway bill, A4 landscape',
    'courier-posmy-thermal' => 'Pos Malaysia airway bill, A6 thermal',
    'courier-dhlec' => 'DHL eCommerce 4×6 label (synthetic PNG label)',
];
// invoice-10pages/-40pages: invoice-long's 60 product rows cycled to 200/895, then its spacer row
$long = file_get_contents(__DIR__ . '/onpay/invoice-long.html');
$p = strpos($long, 'class="products"');
$a = strpos($long, '<tbody>', $p) + strlen('<tbody>');
$b = strpos($long, '</tbody>', $a);
preg_match_all('#\s*<tr>.*?</tr>#s', substr($long, $a, $b - $a), $m);
$products = array_slice($m[0], 0, 60);
foreach (['invoice-10pages' => 200, 'invoice-40pages' => 895] as $name => $count) {
    $rows = '';
    for ($i = 0; $i < $count; $i++) {
        $rows .= $products[$i % 60];
    }
    $rows .= $m[0][60] . "\n            ";
    file_put_contents(__DIR__ . "/onpay/$name.html", substr($long, 0, $a) . $rows . substr($long, $b));
    copy(__DIR__ . '/onpay/invoice-long.json', __DIR__ . "/onpay/$name.json");
}

foreach ($onpay as $n => $d) {
    $index .= "| `onpay/$n` | $d |\n";
}
$index .= "\n## Features\n\n| Fixture | Task |\n| --- | --- |\n";

foreach ($f as $name => $spec) {
    [$task, $body] = $spec;
    $options = $spec[2] ?? [];
    $canvas = $options['canvas'] ?? null;
    if (is_array($body)) {
        $html = $body['doc'];
    } else {
        $html = "<!DOCTYPE html>\n<html>\n<head>\n<meta charset=\"utf-8\">\n<style>body { font-family: Helvetica; font-size: 10pt; }</style>\n</head>\n<body>\n$body\n</body>\n</html>\n";
    }
    file_put_contents("$dir/$name.html", $html);
    if ($options) {
        file_put_contents("$dir/$name.json", json_encode($options, JSON_UNESCAPED_SLASHES | JSON_PRETTY_PRINT) . "\n");
    }
    $index .= "| `features/$name` | $task |\n";
}

$index .= "\n## dompdf test documents\n\nFrom dompdf v3.1.6 `tests/_files` (OutputTest), fetched once; dompdf's expected PDFs aren't copied, as the harness renders them with the pinned reference.\n\n| Fixture |\n| --- |\n";
$it = new RecursiveIteratorIterator(new RecursiveDirectoryIterator(__DIR__ . '/dompdf', FilesystemIterator::SKIP_DOTS));
$list = [];
foreach ($it as $file) {
    if (str_ends_with($file->getFilename(), '.html')) {
        $list[] = str_replace(DIRECTORY_SEPARATOR, '/', substr($file->getPathname(), strlen(__DIR__) + 1, -5));
    }
}
sort($list);
foreach ($list as $l) {
    $index .= "| `$l` |\n";
}

file_put_contents(__DIR__ . '/index.md', $index);
echo count($f), " feature fixtures written\n";
