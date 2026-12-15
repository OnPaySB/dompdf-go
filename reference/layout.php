<?php

/**
 * Dumps the reflowed frame tree of an HTML file, to compare with Go's layout package.
 *
 * Usage: php layout.php <input.html>
 *
 * The pipeline is render()'s up to and including reflow: loadHtml, processHtml,
 * apply_styles, the @page style preparation, the Factory decorations and
 * $root->reflow(). The reflow runs the real FrameReflower\Page driver; its
 * render step throws (instead of painting) so the dump sees the tree after the
 * first page's reflow, before dispose. Options come from <input>.json beside
 * the HTML, as in render.php.
 *
 * The dump is the frames.php-style tree after reflow, then one line per frame:
 * `layout <path/index> <decorator> <node> <x> <y> <content w> <content h>
 * <margin box w> <margin box h>`, in pt with %.6F, "null" for unset positions.
 * The path is the child indexes from the root ("0", "0.1", ...). Values escape
 * \\, \t, \n and \r.
 */

ini_set('display_errors', 'stderr');

require __DIR__ . '/vendor/autoload.php';

use Dompdf\Dompdf;
use Dompdf\Frame\Factory;
use Dompdf\LineBox;
use Dompdf\Options;

[$_, $input] = $argv;

// Options as render.php reads them (dompdf option names, plus "paper")
$optionsFile = is_file(preg_replace('/\.html?$/', '', $input) . '.json') ? preg_replace('/\.html?$/', '', $input) . '.json' : null;
$config = $optionsFile ? json_decode(file_get_contents($optionsFile), true, flags: JSON_THROW_ON_ERROR) : [];
$paper = $config['paper'] ?? null;
unset($config['paper'], $config['canvas']);

$fontDir = __DIR__ . '/fonts';
if (!is_dir($fontDir)) {
    mkdir($fontDir);
}
// The chroot is the nearest "fixtures" directory above the input (so fixtures can share assets), else the input's directory
$chroot = dirname(realpath($input));
for ($d = $chroot; dirname($d) !== $d; $d = dirname($d)) {
    if (basename($d) === 'fixtures') {
        $chroot = $d;
        break;
    }
}
$config += ['fontDir' => $fontDir, 'fontCache' => $fontDir, 'chroot' => $chroot];

$dompdf = new Dompdf(new Options($config));
$dompdf->setBasePath(dirname(realpath($input)) . DIRECTORY_SEPARATOR);
if ($paper !== null) {
    $dompdf->setPaper(...$paper);
}
$dompdf->loadHtml(file_get_contents($input));

// processHtml is private; render() calls it before apply_styles and the decorations.
$method = new ReflectionMethod($dompdf, 'processHtml');
$method->setAccessible(true);
$method->invoke($dompdf);

$dompdf->getCss()->apply_styles($dompdf->getTree());

// @page style rules: size, margins (render())
$tree = $dompdf->getTree();
$pageStyles = $dompdf->getCss()->get_page_styles();
$basePageStyle = $pageStyles["base"];
unset($pageStyles["base"]);

foreach ($pageStyles as $pageStyle) {
    $pageStyle->inherit($basePageStyle);
}

// Set paper size if defined via CSS
if (is_array($basePageStyle->size)) {
    [$width, $height] = $basePageStyle->size;
    $dompdf->setPaper([0, 0, $width, $height]);
}

// Create a new canvas instance if the current one does not match the
// desired paper size
$canvasWidth = $dompdf->getCanvas()->get_width();
$canvasHeight = $dompdf->getCanvas()->get_height();
$size = $dompdf->getPaperSize();

if (
    \Dompdf\Helpers::lengthEqual($canvasWidth, $size[2]) === false ||
    \Dompdf\Helpers::lengthEqual($canvasHeight, $size[3]) === false
) {
    $ref = new ReflectionProperty(Dompdf::class, 'canvas');
    $ref->setAccessible(true);
    $canvas = \Dompdf\Adapter\CanvasFactory::get_instance($dompdf, $dompdf->getPaperSize(), $dompdf->getPaperOrientation());
    $ref->setValue($dompdf, $canvas);
    $dompdf->getFontMetrics()->setCanvas($canvas);
}

$canvas = $dompdf->getCanvas();

LineBox::reset_float_reflow_limit(); // FIXME smelly hack

$root_frame = $tree->get_root();
$root = Factory::decorate_root($root_frame, $dompdf);
foreach ($tree as $frame) {
    if ($frame === $root_frame) {
        continue;
    }
    Factory::decorate_frame($frame, $dompdf, $root);
}

$root->set_containing_block(0, 0, $canvas->get_width(), $canvas->get_height());

// The reflow driver renders each page; the renderer stub dumps the whole tree
// at that point instead (after the page's reflow, before the previous page's
// frames are disposed), and the reflow carries on with the next page.
$root->set_renderer(new class($root) {
    private $root;
    private $page = 0;
    public function __construct($root)
    {
        $this->root = $root;
    }
    public function render($frame)
    {
        $this->page++;
        echo "page ", $this->page, "\n";
        dump_all($this->root);
    }
    public function new_page()
    {
    }
});

$root->reflow();

// Dump ------------------------------------------------------------------

function esc($s)
{
    return str_replace(["\\", "\t", "\n", "\r"], ["\\\\", "\\t", "\\n", "\\r"], (string) $s);
}

function short($class)
{
    $pos = strrpos($class, "\\");
    return $pos === false ? $class : substr($class, $pos + 1);
}

function node_desc($node)
{
    if ($node->nodeName === "dompdf_generated") {
        return "generated";
    }
    if ($node->nodeName === "#text") {
        return "text " . esc($node->nodeValue);
    }
    return "elem " . esc($node->nodeName);
}

function fmt($v)
{
    return sprintf("%.6F", $v);
}

function fmt_pos($v)
{
    return $v === null ? "null" : fmt($v);
}

function dump_tree($frame, $depth)
{
    $pad = str_repeat("  ", $depth);
    $decorator = short(get_class($frame));
    $style = $frame->get_style();
    $positioner = ($p = $frame->get_positioner()) ? short(get_class($p)) : "-";
    $reflower = ($r = $frame->get_reflower()) ? short(get_class($r)) : "-";
    echo $pad, "frame ", $decorator, " ", node_desc($frame->get_node()), " ", esc($style->display), " ", $positioner, " ", $reflower, "\n";

    for ($child = $frame->get_first_child(); $child; $child = $child->get_next_sibling()) {
        dump_tree($child, $depth + 1);
    }
}

function dump_layout($frame, $path)
{
    $pos = $frame->get_position();
    $cb = $frame->get_content_box();
    echo "layout ", $path, " ", short(get_class($frame)), " ", node_desc($frame->get_node()),
        " ", fmt_pos($pos["x"]), " ", fmt_pos($pos["y"]),
        " ", fmt($cb["w"]), " ", fmt($cb["h"]),
        " ", fmt($frame->get_margin_width()), " ", fmt($frame->get_margin_height()), "\n";

    $i = 0;
    for ($child = $frame->get_first_child(); $child; $child = $child->get_next_sibling()) {
        dump_layout($child, $path . "." . $i);
        $i++;
    }
}

function dump_all($root)
{
    echo "doc\n";
    dump_tree($root, 1);
    echo "layout\n";
    dump_layout($root, "0");
}
