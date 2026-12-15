<?php

/**
 * Dumps every computed and used style value of every element of an HTML file, to compare with
 * Go's style package after the cascade (the M7 done condition).
 *
 * Usage: php computed.php <input.html>
 *
 * The styles are the real ones: loadHtml, processHtml and apply_styles, as render() runs them.
 * The dump is one line per value: `value <element-index> <property> <typed value>`, with the
 * elements numbered in document order (the same numbering as reference/match.php). Typed values
 * are `null`, `b 1|0`, `n <%.10F>`, `s <escaped>`, `a[<key>=<value>,...]` and
 * `o <class> <public properties>`. Text escapes \\, \t, \n and \r.
 */

ini_set('display_errors', 'stderr');

require __DIR__ . '/vendor/autoload.php';

use Dompdf\Dompdf;
use Dompdf\Options;

[$_, $input] = $argv;

$options = new Options(['fontDir' => __DIR__ . '/fonts', 'fontCache' => __DIR__ . '/fonts']);
$dompdf = new Dompdf($options);
$dompdf->setBasePath(dirname(realpath($input)) . DIRECTORY_SEPARATOR);
$dompdf->loadHtml(file_get_contents($input));

$method = new ReflectionMethod($dompdf, 'processHtml');
$method->setAccessible(true);
$method->invoke($dompdf);

$tree = $dompdf->getTree();
$dompdf->getCss()->apply_styles($tree);

function esc($s)
{
    return str_replace(["\\", "\t", "\n", "\r"], ["\\\\", "\\t", "\\n", "\\r"], (string) $s);
}

function val($v)
{
    if ($v === null) {
        return "null";
    }
    if (is_bool($v)) {
        return "b " . ($v ? "1" : "0");
    }
    if (is_int($v) || is_float($v)) {
        return "n " . sprintf("%.10F", $v);
    }
    if (is_string($v)) {
        return "s " . esc($v);
    }
    if (is_array($v)) {
        $parts = [];
        foreach ($v as $k => $x) {
            $parts[] = esc((string) $k) . "=" . val($x);
        }
        return "a[" . implode(",", $parts) . "]";
    }
    if (is_object($v)) {
        $class = get_class($v);
        $pos = strrpos($class, "\\");
        $short = $pos === false ? $class : substr($class, $pos + 1);
        $parts = [];
        foreach ((new ReflectionObject($v))->getProperties(ReflectionProperty::IS_PUBLIC) as $prop) {
            $parts[] = $prop->getName() . "=" . val($prop->getValue($v));
        }
        return "o " . $short . " " . implode(",", $parts);
    }
    return "?";
}

// Every property name of the Style defaults table, sorted for a stable order.
$defaults = new ReflectionProperty(\Dompdf\Css\Style::class, '_defaults');
$defaults->setAccessible(true);
$props = array_keys($defaults->getValue());
sort($props);

$index = 0;
foreach ($tree as $frame) {
    $node = $frame->get_node();
    if ($node->nodeType !== XML_ELEMENT_NODE || $node->nodeName === "dompdf_generated") {
        continue;
    }
    $style = $frame->get_style();
    echo "elem ", $index, " ", esc($node->nodeName), "\n";
    foreach ($props as $prop) {
        echo "value ", $index, " ", esc($prop), " ", val($style->__get($prop)), "\n";
    }
    $index++;
}
