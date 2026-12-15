<?php

/**
 * Dumps the frame tree dompdf builds for an HTML file, to compare with Go's frame package.
 *
 * Usage: php frames.php <input.html>
 *
 * The tree is the constructed one: loadHtml, processHtml, apply_styles and the Factory
 * decorations (as render() runs them), before reflow. The dump is one frame per line, two
 * spaces of indentation per depth: the decorator class, the node (element name, `text` with its
 * content, or `generated`), the display value, and the positioner and reflower classes.
 * Values escape \\, \t, \n and \r.
 */

ini_set('display_errors', 'stderr');

require __DIR__ . '/vendor/autoload.php';

use Dompdf\Dompdf;
use Dompdf\Frame\Factory;
use Dompdf\Options;

[$_, $input] = $argv;

$options = new Options(['fontDir' => __DIR__ . '/fonts', 'fontCache' => __DIR__ . '/fonts']);
$dompdf = new Dompdf($options);
$dompdf->setBasePath(dirname(realpath($input)) . DIRECTORY_SEPARATOR);
$dompdf->loadHtml(file_get_contents($input));

// processHtml is private; render() calls it before apply_styles and the decorations.
$method = new ReflectionMethod($dompdf, 'processHtml');
$method->setAccessible(true);
$method->invoke($dompdf);

$tree = $dompdf->getTree();
$dompdf->getCss()->apply_styles($tree);

$root = $tree->get_root();
$decorated = Factory::decorate_root($root, $dompdf);
foreach ($tree as $frame) {
    if ($frame === $root) {
        continue;
    }
    Factory::decorate_frame($frame, $dompdf, $root);
}

function esc($s)
{
    return str_replace(["\\", "\t", "\n", "\r"], ["\\\\", "\\t", "\\n", "\\r"], (string) $s);
}

function short($class)
{
    $pos = strrpos($class, "\\");
    return $pos === false ? $class : substr($class, $pos + 1);
}

function dump($frame, $depth)
{
    $pad = str_repeat("  ", $depth);
    $decorator = short(get_class($frame));
    $node = $frame->get_node();
    if ($node->nodeName === "dompdf_generated") {
        $desc = "generated";
    } elseif ($node->nodeName === "#text") {
        $desc = "text " . esc($node->nodeValue);
    } else {
        $desc = "elem " . esc($node->nodeName);
    }
    $style = $frame->get_style();
    $positioner = ($p = $frame->get_positioner()) ? short(get_class($p)) : "-";
    $reflower = ($r = $frame->get_reflower()) ? short(get_class($r)) : "-";
    echo $pad, "frame ", $decorator, " ", $desc, " ", esc($style->display), " ", $positioner, " ", $reflower, "\n";

    for ($child = $frame->get_first_child(); $child; $child = $child->get_next_sibling()) {
        dump($child, $depth + 1);
    }
}

echo "doc\n";
dump($decorated, 1);
