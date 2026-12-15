<?php

/**
 * Dumps the computed and used values of Dompdf\Css\Style (the M7 property
 * system), to compare with Go's style package.
 *
 * Usage: php styles.php <rootDir> <fontDir> <chrootDir> <manifest.json>
 *
 * The manifest lists jobs:
 *   {"name": ..., "type": "style", "base": <base dir>,
 *    "parent": [[prop, value, important(, clearDependencies)]...],
 *    "merge": [[[prop, value, important]...]...],
 *    "decls": [[prop, value, important(, clearDependencies)]...]}
 *   {"name": ..., "type": "attr", "html": <html file>}
 *
 * Style jobs build dompdf Style objects through the real code path: the parent
 * style gets its declarations via set_prop (as _parse_properties does, with
 * clear_dependencies = false), then inherit(null); the child merges one style
 * per merge block, applies its own declarations and inherits from the parent.
 * Attribute jobs run AttributeTranslator::translate_attributes over every
 * element of the parsed document in document order (as Stylesheet::
 * apply_styles does).
 *
 * The dump is one record per line, fields separated by tabs (text fields
 * escaped with \\, \t, \n and \r):
 *   job <name>
 *   decl <prop> <value> <important>            (the input declarations)
 *   pspec <prop>                               (_props_specified, in order)
 *   imp <prop>                                 (_important_props, in order)
 *   spec <prop> <typedvalue>                   (get_specified)
 *   comp <prop> <typedvalue>                   (computed)
 *   used <prop> <typedvalue>                   (__get)
 *   warn <message>                             ($_dompdf_warnings of the job)
 *   attr <index> <tag> <styleattr>             (attribute jobs)
 *
 * Typed values: n (null), i<int>, f<%.10F>, s<escaped string>,
 * p<Class>:<escaped __toString> (content part), a<count>[<key>=<value>...]
 * where keys are #<int> or '<escaped string>, in PHP array order.
 */

ini_set('display_errors', 'stderr');

require __DIR__ . '/vendor/autoload.php';

use Dompdf\Adapter\CPDF;
use Dompdf\Css\AttributeTranslator;
use Dompdf\Css\Style;
use Dompdf\Css\Stylesheet;
use Dompdf\Dompdf;
use Dompdf\FontMetrics;
use Dompdf\Frame;
use Dompdf\Options;

$args = array_values(array_filter(array_slice($argv, 1), fn ($a) => !str_starts_with($a, '--')));
if (count($args) < 4) {
    fwrite(STDERR, "Usage: php styles.php <rootDir> <fontDir> <chrootDir> <manifest.json>\n");
    exit(2);
}
[$rootDir, $fontDir, $chrootDir, $manifestPath] = $args;

$manifest = json_decode(file_get_contents($manifestPath), true, flags: JSON_THROW_ON_ERROR);

// --- dump helpers ------------------------------------------------------------

function esc($s)
{
    $s = str_replace("\\", "\\\\", (string) $s);
    $s = str_replace("\t", "\\t", $s);
    $s = str_replace("\n", "\\n", $s);
    $s = str_replace("\r", "\\r", $s);
    return $s;
}

function line(...$fields)
{
    echo implode("\t", array_map('esc', $fields)), "\n";
}

function dumpVal($v)
{
    if ($v === null) {
        return "n";
    }
    if (is_bool($v)) {
        return $v ? "b1" : "b0";
    }
    if (is_int($v)) {
        return "i" . $v;
    }
    if (is_float($v)) {
        return "f" . sprintf('%.10F', $v);
    }
    if (is_string($v)) {
        return "s" . esc($v);
    }
    if (is_array($v)) {
        $parts = [];
        foreach ($v as $k => $item) {
            $key = is_int($k) ? "#" . $k : "'" . esc($k);
            $parts[] = $key . "=" . dumpVal($item);
        }
        return "a" . count($v) . "[" . implode(",", $parts) . "]";
    }
    if (is_object($v)) {
        return "p" . (new ReflectionClass($v))->getShortName() . ":" . esc((string) $v);
    }
    return "?";
}

// --- one shared Dompdf environment ------------------------------------------

$options = new Options(['fontDir' => $fontDir, 'fontCache' => $fontDir]);
$options->setRootDir($rootDir);
$options->setChroot([$chrootDir]);
$dompdf = new Dompdf($options);
$fontMetrics = new FontMetrics($dompdf->getCanvas(), $options);

$frameRefl = new ReflectionClass(Frame::class);
$frameNodeProp = new ReflectionProperty(Frame::class, '_node');
$frameNodeProp->setAccessible(true);

// fake tree for `rem` resolution: Dompdf::getTree()->get_root()->get_style()
class FakeTree
{
    public $root;
    public function get_root()
    {
        return $this->root;
    }
}

class FakeFrame
{
    private $style;
    public function __construct($style)
    {
        $this->style = $style;
    }
    public function get_style()
    {
        return $this->style;
    }
}

$treeProp = new ReflectionProperty(Dompdf::class, 'tree');
$treeProp->setAccessible(true);
$treeProp->setValue($dompdf, null);

$computedMethod = new ReflectionMethod(Style::class, 'computed');
$computedMethod->setAccessible(true);
$importantProp = new ReflectionProperty(Style::class, '_important_props');
$importantProp->setAccessible(true);
$specifiedProp = new ReflectionProperty(Style::class, '_props_specified');
$specifiedProp->setAccessible(true);
$propsProp = new ReflectionProperty(Style::class, '_props');
$propsProp->setAccessible(true);

function makeStyle($dompdf, $fontMetrics, $base): Style
{
    $css = new Stylesheet($dompdf);
    $css->setFontMetrics($fontMetrics);
    $css->set_protocol("file://");
    $css->set_host("");
    $css->set_base_path($base);
    return new Style($css, Stylesheet::ORIG_AUTHOR);
}

function applyDecls(Style $style, array $decls)
{
    foreach ($decls as $decl) {
        $prop = $decl[0];
        $value = $decl[1];
        $important = (bool) ($decl[2] ?? false);
        $clear = (bool) ($decl[3] ?? false);
        $style->set_prop($prop, $value, $important, $clear);
    }
}

function dumpStyle(Style $style)
{
    global $computedMethod, $importantProp, $specifiedProp, $propsProp;

    foreach ($specifiedProp->getValue($style) as $prop => $_) {
        line("pspec", $prop);
    }
    foreach ($importantProp->getValue($style) as $prop => $_) {
        line("imp", $prop);
    }

    $props = $propsProp->getValue($style);

    // Every property of the defaults table, then the custom properties set on
    // the style, in _props order
    $defaultsProp = new ReflectionProperty(Style::class, '_defaults');
    $defaultsProp->setAccessible(true);
    $order = array_keys($defaultsProp->getValue());
    foreach (array_keys($props) as $prop) {
        if (strpos($prop, '--') === 0) {
            $order[] = $prop;
        }
    }

    foreach ($order as $prop) {
        $spec = $style->get_specified($prop);
        line("spec", $prop, dumpVal($spec));
        $comp = $computedMethod->invoke($style, $prop);
        line("comp", $prop, dumpVal($comp));
        try {
            $used = $style->__get($prop);
            line("used", $prop, dumpVal($used));
        } catch (Throwable $e) {
            line("used", $prop, "e" . esc($e->getMessage()));
        }
    }
}

// --- run the jobs ------------------------------------------------------------

$GLOBALS['__dompdf_warnings'] = [];

foreach ($manifest as $job) {
    $GLOBALS['_dompdf_warnings'] = [];

    echo "job\t", $job["name"], "\n";

    if (($job["type"] ?? "style") === "attr") {
        $dompdf->loadHtml(file_get_contents($job["html"]));
        $dom = $dompdf->getDom();
        $i = 0;
        foreach ($dom->getElementsByTagName('*') as $el) {
            $frame = $frameRefl->newInstanceWithoutConstructor();
            $frameNodeProp->setValue($frame, $el);
            AttributeTranslator::translate_attributes($frame);
            line("attr", (string) $i, $el->nodeName, $el->getAttribute(AttributeTranslator::$_style_attr));
            $i++;
        }
        foreach ($GLOBALS['_dompdf_warnings'] as $w) {
            line("warn", $w);
        }
        continue;
    }

    foreach ($job["decls"] ?? [] as $decl) {
        line("decl", $decl[0], $decl[1], (string) (int) (bool) ($decl[2] ?? false));
    }

    $parent = null;
    if (!empty($job["parent"])) {
        $parent = makeStyle($dompdf, $fontMetrics, $job["base"] ?? "");
        applyDecls($parent, $job["parent"]);
        $parent->inherit(null);
    }

    $style = makeStyle($dompdf, $fontMetrics, $job["base"] ?? "");
    $treeProp->setValue($dompdf, null);
    switch ($job["rem_root"] ?? "") {
        case "self":
            $tree = new FakeTree();
            $tree->root = new FakeFrame($style);
            $treeProp->setValue($dompdf, $tree);
            break;
        case "parent":
            $tree = new FakeTree();
            $tree->root = new FakeFrame($parent);
            $treeProp->setValue($dompdf, $tree);
            break;
    }
    foreach ($job["merge"] ?? [] as $block) {
        $tmp = makeStyle($dompdf, $fontMetrics, $job["base"] ?? "");
        applyDecls($tmp, $block);
        $style->merge($tmp);
    }
    applyDecls($style, $job["decls"] ?? []);
    $style->inherit($parent);

    dumpStyle($style);

    foreach ($GLOBALS['_dompdf_warnings'] as $w) {
        line("warn", $w);
    }
}
