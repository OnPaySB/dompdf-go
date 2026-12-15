<?php

/**
 * Records the Cpdf calls dompdf makes while rendering a fixture, for replaying them against the Go PDF writer.
 *
 * Usage: php trace.php <in.html> <out-dir>
 *
 * Writes <out-dir>/trace.json (constructor arguments, the top-level Cpdf calls, the file identifier) and
 * <out-dir>/expected.pdf (Cpdf output with compression off, so it can be compared byte for byte). Images are
 * copied into <out-dir> so the trace still works after dompdf removes its temporary files.
 */

require __DIR__ . '/vendor/autoload.php';

use Dompdf\Adapter\CPDF as CpdfAdapter;
use Dompdf\Cpdf;
use Dompdf\Dompdf;
use Dompdf\Options;

if ($argc < 3) {
    fwrite(STDERR, "Usage: php trace.php <in.html> <out-dir>\n");
    exit(2);
}

[$_, $input, $outDir] = $argv;

class TraceCpdf extends Cpdf
{
    public array $calls = [];

    public array $images = [];

    public string $outDir = '';

    private int $depth = 0;

    private bool $recording = true;

    // Calls Cpdf makes on itself while writing (a default font selected for an info string) aren't dompdf's
    function output($debug = false)
    {
        $this->recording = false;

        return parent::output($debug);
    }

    private function call(string $method, array $args)
    {
        $top = $this->depth === 0 && $this->recording;
        if ($top) {
            $this->calls[] = [$method, $this->portableArgs($method, $args)];
            $index = count($this->calls) - 1;
        }

        $this->depth++;

        try {
            $result = parent::$method(...$args);
        } finally {
            $this->depth--;
        }

        // Results of queries and object-creating calls, so the replay can check them
        if ($top && (is_float($result) || is_int($result))) {
            $this->calls[$index][] = $result;
        }
        if ($top && TraceAdapter::$depth === 0 && TraceAdapter::$recording && $this === TraceAdapter::$last) {
            TraceAdapter::$canvas[] = ['cpdf', $this->calls[$index]];
        }

        return $result;
    }

    private function portableArgs(string $method, array $args): array
    {
        if (in_array($method, ['addPngFromFile', 'addJpegFromFile', 'addSvgFromFile'], true)) {
            $args[0] = $this->copyImage($args[0]);
        }

        return $args;
    }

    public function copyImage(string $file): string
    {
        if (str_starts_with($file, 'data:') || !is_file($file)) {
            return $file;
        }

        if (!isset($this->images[$file])) {
            $name = 'img' . count($this->images) . '-' . basename($file);
            copy($file, "$this->outDir/$name");
            $this->images[$file] = $name;
        }

        return '@' . $this->images[$file];
    }

    function selectFont($fontName, $encoding = '', $set = true, $isSubsetting = true) { return $this->call(__FUNCTION__, func_get_args()); }
    public function addInfo($label, string $value = ""): void { $this->call(__FUNCTION__, func_get_args()); }
    function saveState($pageEnd = 0) { return $this->call(__FUNCTION__, func_get_args()); }
    function restoreState($pageEnd = 0) { return $this->call(__FUNCTION__, func_get_args()); }
    function setColor($color, $force = false) { return $this->call(__FUNCTION__, func_get_args()); }
    function setStrokeColor($color, $force = false) { return $this->call(__FUNCTION__, func_get_args()); }
    function setLineStyle($width = 1, $cap = '', $join = '', $dash = '', $phase = 0) { return $this->call(__FUNCTION__, func_get_args()); }
    public function setLineTransparency(string $mode, float $opacity): void { $this->call(__FUNCTION__, func_get_args()); }
    public function setFillTransparency(string $mode, float $opacity): void { $this->call(__FUNCTION__, func_get_args()); }
    function line($x1, $y1, $x2, $y2, $stroke = true) { return $this->call(__FUNCTION__, func_get_args()); }
    function curve($x0, $y0, $x1, $y1, $x2, $y2, $x3, $y3) { return $this->call(__FUNCTION__, func_get_args()); }
    function ellipse($x0, $y0, $r1, $r2 = 0, $angle = 0, $nSeg = 8, $astart = 0, $afinish = 360, $close = true, $fill = false, $stroke = true, $incomplete = false) { return $this->call(__FUNCTION__, func_get_args()); }
    public function polygon(array $p, bool $fill = false): void { $this->call(__FUNCTION__, func_get_args()); }
    function filledRectangle($x1, $y1, $width, $height) { return $this->call(__FUNCTION__, func_get_args()); }
    function rectangle($x1, $y1, $width, $height) { return $this->call(__FUNCTION__, func_get_args()); }
    function rect($x1, $y1, $width, $height) { return $this->call(__FUNCTION__, func_get_args()); }
    function stroke(bool $close = false) { return $this->call(__FUNCTION__, func_get_args()); }
    function fill() { return $this->call(__FUNCTION__, func_get_args()); }
    function fillStroke(bool $close = false) { return $this->call(__FUNCTION__, func_get_args()); }
    function save() { return $this->call(__FUNCTION__, func_get_args()); }
    function restore() { return $this->call(__FUNCTION__, func_get_args()); }
    function clippingRectangle($x1, $y1, $width, $height) { return $this->call(__FUNCTION__, func_get_args()); }
    function clippingRectangleRounded($x1, $y1, $w, $h, $rTL, $rTR, $rBR, $rBL) { return $this->call(__FUNCTION__, func_get_args()); }
    public function clippingPolygon(array $p): void { $this->call(__FUNCTION__, func_get_args()); }
    function clip() { return $this->call(__FUNCTION__, func_get_args()); }
    function clippingEnd() { return $this->call(__FUNCTION__, func_get_args()); }
    function scale($s_x, $s_y, $x, $y) { return $this->call(__FUNCTION__, func_get_args()); }
    function translate($t_x, $t_y) { return $this->call(__FUNCTION__, func_get_args()); }
    function rotate($angle, $x, $y) { return $this->call(__FUNCTION__, func_get_args()); }
    function skew($angle_x, $angle_y, $x, $y) { return $this->call(__FUNCTION__, func_get_args()); }
    function transform($tm) { return $this->call(__FUNCTION__, func_get_args()); }
    function newPage($insert = 0, $id = 0, $pos = 'after') { return $this->call(__FUNCTION__, func_get_args()); }
    function addText($x, $y, $size, $text, $angle = 0, $wordSpaceAdjust = 0, $charSpaceAdjust = 0, $smallCaps = false) { return $this->call(__FUNCTION__, func_get_args()); }
    function addPngFromFile($file, $x, $y, $w = 0, $h = 0) { return $this->call(__FUNCTION__, func_get_args()); }
    // dompdf's background renderer hands Cpdf a GD image: save the PNG Cpdf encodes from it
    function addImagePng(&$img, $file, $x, $y, $w = 0.0, $h = 0.0, $is_mask = false, $mask = null)
    {
        if ($this->depth === 0 && $this->recording) {
            $png = null;
            if ($img && !isset($this->imagelist[$file])) {
                imagesavealpha($img, false);
                ob_start();
                imagepng($img);
                $png = 'gd' . count($this->calls) . '.png';
                file_put_contents("$this->outDir/$png", ob_get_clean());
                $png = "@$png";
            }
            $this->calls[] = ['addImagePng', [$png, $file, $x, $y, $w, $h, $is_mask, $mask]];
            if (TraceAdapter::$depth === 0 && TraceAdapter::$recording && $this === TraceAdapter::$last) {
                TraceAdapter::$canvas[] = ['cpdf', end($this->calls)];
            }
        }

        $this->depth++;
        try {
            parent::addImagePng($img, $file, $x, $y, $w, $h, $is_mask, $mask);
        } finally {
            $this->depth--;
        }
    }
    function addJpegFromFile($img, $x, $y, $w = 0, $h = 0) { return $this->call(__FUNCTION__, func_get_args()); }
    function addSvgFromFile($file, $x, $y, $w = 0, $h = 0) { return $this->call(__FUNCTION__, func_get_args()); }
    function addLink($url, $x0, $y0, $x1, $y1) { return $this->call(__FUNCTION__, func_get_args()); }
    function addInternalLink($label, $x0, $y0, $x1, $y1) { return $this->call(__FUNCTION__, func_get_args()); }
    function addDestination($label, $style, $a = 0, $b = 0, $c = 0) { return $this->call(__FUNCTION__, func_get_args()); }
    function openHere($style, $a = 0, $b = 0, $c = 0) { return $this->call(__FUNCTION__, func_get_args()); }
    function addJavascript($code) { return $this->call(__FUNCTION__, func_get_args()); }
    function openObject() { return $this->call(__FUNCTION__, func_get_args()); }
    function reopenObject($id) { return $this->call(__FUNCTION__, func_get_args()); }
    function closeObject() { return $this->call(__FUNCTION__, func_get_args()); }
    function stopObject($id) { return $this->call(__FUNCTION__, func_get_args()); }
    function addObject($id, $options = 'add') { return $this->call(__FUNCTION__, func_get_args()); }
    function setEncryption($userPass = '', $ownerPass = '', $pc = []) { return $this->call(__FUNCTION__, func_get_args()); }

    // Queries are recorded too, since they can select fonts (and so create objects)
    public function getTextWidth(float $size, string $text, float $wordSpacing = 0.0, float $charSpacing = 0.0): float { return $this->call(__FUNCTION__, func_get_args()); }
    public function getFontHeight(float $size): float { return $this->call(__FUNCTION__, func_get_args()); }
    public function getFontXHeight(float $size): float { return $this->call(__FUNCTION__, func_get_args()); }
    public function getFontDescender(float $size): float { return $this->call(__FUNCTION__, func_get_args()); }
}

class TraceAdapter extends CpdfAdapter
{
    public static TraceCpdf $last;

    public static string $outDir;

    public function __construct($paper = "letter", string $orientation = "portrait", ?Dompdf $dompdf = null)
    {
        parent::__construct($paper, $orientation, $dompdf);

        // Rebuild the Cpdf as a recorder, repeating what the parent constructor did with it
        $old = $this->_pdf;
        $options = $this->_dompdf->getOptions();
        $pdf = new TraceCpdf($old->objects[3]['info']['mediaBox'], true, $options->getFontCache(), $options->getTempDir());
        $pdf->outDir = self::$outDir;

        foreach ($old->objects[$old->infoObject]['info'] as $label => $value) {
            $pdf->addInfo($label, $value);
        }

        $this->_pdf = $pdf;
        $this->_pages = [$pdf->getFirstPageId()];
        self::$last = $pdf;
        self::$args = [$old->objects[3]['info']['mediaBox'], true, $options->getFontCache(), $options->getTempDir()];
        self::$info = $old->objects[$old->infoObject]['info'];
        self::$options = [$options->getFontHeightRatio(), $options->getIsFontSubsettingEnabled()];
        self::$canvas = [];
        self::$recording = true;
    }

    public static array $args;

    // Top-level adapter calls, and Cpdf calls made outside the adapter, for replaying against the Go canvas
    public static array $canvas = [];

    public static array $info = [];

    public static array $options = [];

    public static int $depth = 0;

    public static bool $recording = false;

    private function rec(string $method, array $args, ?array $portable = null)
    {
        $top = self::$depth === 0 && self::$recording && $this->_pdf === self::$last;
        if ($top) {
            self::$canvas[] = [$method, $portable ?? $args];
            $index = count(self::$canvas) - 1;
        }

        self::$depth++;
        try {
            $result = parent::$method(...$args);
        } finally {
            self::$depth--;
        }

        if ($top && (is_float($result) || is_int($result) || is_bool($result))) {
            self::$canvas[$index][] = $result;
        }

        return $result;
    }

    public function add_info(string $label, string $value): void { $this->rec(__FUNCTION__, func_get_args()); }
    public function open_object() { return $this->rec(__FUNCTION__, func_get_args()); }
    public function reopen_object($object) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function close_object() { return $this->rec(__FUNCTION__, func_get_args()); }
    public function add_object($object, $where = 'all') { return $this->rec(__FUNCTION__, func_get_args()); }
    public function stop_object($object) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function set_page_number($num) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function set_page_count($count) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function set_opacity(float $opacity, string $mode = "Normal"): void { $this->rec(__FUNCTION__, func_get_args()); }
    public function set_default_view($view, $options = []) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function line($x1, $y1, $x2, $y2, $color, $width, $style = [], $cap = "butt") { return $this->rec(__FUNCTION__, func_get_args()); }
    public function arc($x, $y, $r1, $r2, $astart, $aend, $color, $width, $style = [], $cap = "butt") { return $this->rec(__FUNCTION__, func_get_args()); }
    public function rectangle($x1, $y1, $w, $h, $color, $width, $style = [], $cap = "butt") { return $this->rec(__FUNCTION__, func_get_args()); }
    public function filled_rectangle($x1, $y1, $w, $h, $color) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function clipping_rectangle($x1, $y1, $w, $h) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function clipping_roundrectangle($x1, $y1, $w, $h, $rTL, $rTR, $rBR, $rBL) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function clipping_polygon(array $points): void { $this->rec(__FUNCTION__, func_get_args()); }
    public function clipping_end() { return $this->rec(__FUNCTION__, func_get_args()); }
    public function save() { return $this->rec(__FUNCTION__, func_get_args()); }
    public function restore() { return $this->rec(__FUNCTION__, func_get_args()); }
    public function rotate($angle, $x, $y) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function skew($angle_x, $angle_y, $x, $y) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function scale($s_x, $s_y, $x, $y) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function translate($t_x, $t_y) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function transform($a, $b, $c, $d, $e, $f) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function polygon($points, $color, $width = null, $style = [], $fill = false) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function circle($x, $y, $r, $color, $width = null, $style = [], $fill = false) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function select($x, $y, $w, $h, $font, $size, $color = [0, 0, 0], $opts = []) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function textarea($x, $y, $w, $h, $font, $size, $color = [0, 0, 0]) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function input($x, $y, $w, $h, $type, $font, $size, $color = [0, 0, 0]) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function text($x, $y, $text, $font, $size, $color = [0, 0, 0], $word_space = 0.0, $char_space = 0.0, $angle = 0.0) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function javascript($code) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function add_named_dest($anchorname) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function add_link($url, $x, $y, $width, $height) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function font_supports_char(string $font, string $char): bool { return $this->rec(__FUNCTION__, func_get_args()); }
    public function get_text_width($text, $font, $size, $word_spacing = 0.0, $char_spacing = 0.0) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function get_font_height($font, $size) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function get_font_baseline($font, $size) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function page_text($x, $y, $text, $font, $size, $color = [0, 0, 0], $word_space = 0.0, $char_space = 0.0, $angle = 0.0) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function page_line($x1, $y1, $x2, $y2, $color, $width, $style = []) { return $this->rec(__FUNCTION__, func_get_args()); }
    public function new_page() { return $this->rec(__FUNCTION__, func_get_args()); }
    // Callbacks can't be recorded: mark the trace as not replayable on the canvas
    public function page_script($callback): void { $this->rec(__FUNCTION__, func_get_args(), []); }

    // Images: the type dompdf detects and, for converted types, the PNG it hands Cpdf
    public function image($img, $x, $y, $w, $h, $resolution = "normal")
    {
        $top = self::$depth === 0 && self::$recording && $this->_pdf === self::$last;
        $result = $this->rec(__FUNCTION__, func_get_args());
        if ($top) {
            [, , $type] = \Dompdf\Helpers::dompdf_getimagesize($img, $this->get_dompdf()->getHttpContext());
            $png = in_array($type, ['gif', 'bmp', 'webp'], true) ? \Dompdf\Image\Cache::getTempImage($img) : null;
            $last = &self::$canvas[count(self::$canvas) - 1];
            $last[1] = [self::$last->copyImage($img), $x, $y, $w, $h, $resolution, $type, $png ? self::$last->copyImage($png) : null];
        }

        return $result;
    }
}

if (!is_dir($outDir)) {
    mkdir($outDir, 0777, true);
}
TraceAdapter::$outDir = realpath($outDir);

// Same setup as render.php
$configFile = preg_replace('/\.html?$/', '', $input) . '.json';
$config = is_file($configFile) ? json_decode(file_get_contents($configFile), true, flags: JSON_THROW_ON_ERROR) : [];
$paper = $config['paper'] ?? null;
$canvasOps = $config['canvas'] ?? [];
unset($config['paper'], $config['canvas']);

$fontDir = __DIR__ . '/fonts';
$chroot = dirname(realpath($input));
for ($d = $chroot; dirname($d) !== $d; $d = dirname($d)) {
    if (basename($d) === 'fixtures') {
        $chroot = $d;
        break;
    }
}
$config += ['fontDir' => $fontDir, 'fontCache' => $fontDir, 'chroot' => $chroot];

$options = new Options($config);
$options->setPdfBackend(TraceAdapter::class);

$dompdf = new Dompdf($options);
$dompdf->setBasePath(dirname(realpath($input)) . DIRECTORY_SEPARATOR);
if ($paper !== null) {
    $dompdf->setPaper(...$paper);
}
$dompdf->loadHtml(file_get_contents($input));
$dompdf->render();

foreach ($canvasOps as $op) {
    $canvas = $dompdf->getCanvas();
    match ($op[0]) {
        'page_text' => $canvas->page_text($op[1], $op[2], $op[3], $dompdf->getFontMetrics()->getFont($op[4]), $op[5], $op[6]),
        'page_line' => $canvas->page_line($op[1], $op[2], $op[3], $op[4], $op[5], $op[6]),
    };
}

TraceAdapter::$recording = false;
$pdf = TraceAdapter::$last;
$out = $pdf->output(true);
file_put_contents("$outDir/expected.pdf", $out);

$trace = [
    'args' => TraceAdapter::$args,
    'fileIdentifier' => $pdf->fileIdentifier,
    'calls' => $pdf->calls,
    'canvasInfo' => TraceAdapter::$info,
    'canvasOptions' => TraceAdapter::$options,
    'canvas' => TraceAdapter::$canvas,
];
file_put_contents(
    "$outDir/trace.json",
    json_encode($trace, JSON_PRESERVE_ZERO_FRACTION | JSON_UNESCAPED_SLASHES | JSON_INVALID_UTF8_SUBSTITUTE | JSON_THROW_ON_ERROR)
);

echo json_encode(['calls' => count($pdf->calls), 'bytes' => strlen($out)]), "\n";
