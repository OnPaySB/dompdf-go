<?php

/**
 * Dumps the CSS parsing state of Dompdf\Css\Stylesheet (the M6 tasks cover), to
 * compare with Go's css package.
 *
 * Usage: php rules.php <rootDir> <fontDir> <chrootDir> <manifest.json>
 *
 * The manifest lists stylesheet jobs: [{"name": ..., "origin": 1..3, "base": <base
 * dir>, "css": <path to the CSS text>}]. Each job runs on a fresh Stylesheet,
 * loaded through an instrumented copy of the class that records the raw
 * (property, value, important) triples _parse_properties feeds to Style::set_prop
 * and the @font-face sources _parse_font_face extracts. Font registration is
 * stubbed out (registerFont returns false), so every accepted source is tried.
 *
 * The dump is one record per line, fields separated by tabs (text fields escaped
 * with \\, \t, \n, \r and \x1e, \x1f for the embedded separators):
 *   sheet <name>
 *   blob <hash> <uri>                                (parse order)
 *   rule <selector> <origin> <specificity> <media> <query> <pseudo> <decls>
 *   page <key> <decls>                               (@page blocks in parse order)
 *   ff <decls>                                       (@font-face descriptors)
 *   ffsrc <uri> <format> <path>                      (its accepted sources)
 * Decls is a list of (property \x1f value \x1f important) joined with \x1e;
 * media is a list of query groups (triples feature \x1f operator \x1f value
 * joined with \x1f, groups joined with \x1e; a null condition is "N", a string
 * one "S" + text). Values are PHP strings dumped verbatim.
 */

ini_set('display_errors', 'stderr');

require __DIR__ . '/vendor/autoload.php';

use Dompdf\Dompdf;
use Dompdf\Options;

$args = array_values(array_filter(array_slice($argv, 1), fn ($a) => !str_starts_with($a, '--')));
if (count($args) < 4) {
    fwrite(STDERR, "Usage: php rules.php <rootDir> <fontDir> <chrootDir> <manifest.json>\n");
    exit(2);
}
[$rootDir, $fontDir, $chrootDir, $manifestPath] = $args;

$manifest = json_decode(file_get_contents($manifestPath), true, flags: JSON_THROW_ON_ERROR);

// --- instrumented copy of Stylesheet.php -------------------------------------

class SpyFontMetrics extends \Dompdf\FontMetrics
{
    public function registerFont($style, $remoteFile, $context = null)
    {
        // Never register: _parse_font_face then tries every accepted source.
        return false;
    }
}

$src = file_get_contents(__DIR__ . '/vendor/dompdf/dompdf/src/Css/Stylesheet.php');
$src = str_replace("\r\n", "\n", $src);
$src = preg_replace('/^<\?php\s*/', '', $src, 1);

function munge(&$src, $from, $to)
{
    $n = substr_count($src, $from);
    if ($n !== 1) {
        fwrite(STDERR, "rules.php: expected 1 occurrence of " . var_export($from, true) . ", found $n\n");
        exit(1);
    }
    $src = str_replace($from, $to, $src);
}

munge($src, "class Stylesheet\n", "class StylesheetSpy extends Stylesheet\n");
munge(
    $src,
    "        \$delims = ['\"' => '\"', \"'\" => \"'\", '(' => ')'];",
    "        \$GLOBALS[\"__spy_calls\"][] = [\"ctx\" => \$GLOBALS[\"__spy_ctx\"] ?? \"rule\", \"key\" => \$GLOBALS[\"__spy_page_key\"] ?? \"\", \"sid\" => 0, \"decls\" => []];\n" .
    "        \$delims = ['\"' => '\"', \"'\" => \"'\", '(' => ')'];"
);
munge(
    $src,
    '        $style = new Style($this, Stylesheet::ORIG_AUTHOR);',
    '        $style = new Style($this, Stylesheet::ORIG_AUTHOR);' . "\n" .
    // keep the object alive: spl_object_id values are reused after garbage collection
    '        $GLOBALS["__spy_calls"][count($GLOBALS["__spy_calls"]) - 1]["sid"] = spl_object_id($style);' . "\n" .
    '        $GLOBALS["__spy_calls"][count($GLOBALS["__spy_calls"]) - 1]["obj"] = $style;'
);
munge(
    $src,
    '            $style->set_prop($prop_name, $value, $important, false);',
    '            $style->set_prop($prop_name, $value, $important, false);' . "\n" .
    '            $GLOBALS["__spy_calls"][count($GLOBALS["__spy_calls"]) - 1]["decls"][] = [$prop_name, $value, $important];'
);
munge(
    $src,
    '        $descriptors = $this->_parse_properties($str);',
    '        $GLOBALS["__spy_ctx"] = "ff";' . "\n" .
    '        $descriptors = $this->_parse_properties($str);' . "\n" .
    '        $GLOBALS["__spy_ff"][] = ["sid" => spl_object_id($descriptors), "sources" => []];'
);
munge(
    $src,
    '                $valid_sources[] = $source_info;',
    '                $valid_sources[] = $source_info;' . "\n" .
    '                $GLOBALS["__spy_ff"][count($GLOBALS["__spy_ff"]) - 1]["sources"][] = $source_info;'
);
munge(
    $src,
    '            $style = $this->_parse_properties(trim(mb_substr($sect, $i + 1, null, "UTF-8")));',
    '            $GLOBALS["__spy_ctx"] = "rule";' . "\n" .
    '            $style = $this->_parse_properties(trim(mb_substr($sect, $i + 1, null, "UTF-8")));'
);
munge(
    $src,
    '                        if (empty($this->_page_styles[$key])) {',
    '                        $GLOBALS["__spy_ctx"] = "page"; $GLOBALS["__spy_page_key"] = $key;' . "\n" .
    '                        if (empty($this->_page_styles[$key])) {'
);

eval($src);

// --- dump helpers ------------------------------------------------------------

function esc($s)
{
    $s = str_replace("\\", "\\\\", (string) $s);
    $s = str_replace("\t", "\\t", $s);
    $s = str_replace("\n", "\\n", $s);
    $s = str_replace("\r", "\\r", $s);
    $s = str_replace("\x1e", "\\x1e", $s);
    $s = str_replace("\x1f", "\\x1f", $s);
    return $s;
}

function line(...$fields)
{
    echo implode("\t", array_map('esc', $fields)), "\n";
}

function declsStr($decls)
{
    $parts = [];
    foreach ($decls as [$prop, $value, $important]) {
        $parts[] = $prop . "\x1f" . $value . "\x1f" . ($important ? "1" : "0");
    }
    return implode("\x1e", $parts);
}

function mediaStr($mediaQueries)
{
    $groups = [];
    foreach ($mediaQueries as $group) {
        $triples = [];
        foreach ($group as [$feature, $value, $operator]) {
            $triples[] = $feature . "\x1f" . $operator . "\x1f" . ($value === null ? "N" : "S" . $value);
        }
        $groups[] = implode("\x1f", $triples);
    }
    return implode("\x1e", $groups);
}

// --- run the jobs ------------------------------------------------------------

foreach ($manifest as $job) {
    $GLOBALS["__spy_calls"] = [];
    $GLOBALS["__spy_ff"] = [];
    $GLOBALS["__spy_ctx"] = "rule";

    $options = new Options(['fontDir' => $fontDir, 'fontCache' => $fontDir]);
    $options->setRootDir($rootDir);
    $options->setChroot([$chrootDir]);
    $dompdf = new Dompdf($options);
    $css = new \Dompdf\Css\StylesheetSpy($dompdf);
    $css->setFontMetrics(new SpyFontMetrics($dompdf->getCanvas(), $options));
    $css->set_protocol("file://");
    $css->set_host("");
    $css->set_base_path($job["base"]);

    $text = file_get_contents($job["css"]);
    $css->load_css($text, $job["origin"]);

    echo "sheet\t", $job["name"], "\n";

    // the raw declarations of each _parse_properties call, by the object id of
    // the Style it produced
    $declsBySid = [];
    foreach ($GLOBALS["__spy_calls"] as $call) {
        $declsBySid[$call["sid"]] = $call["decls"];
    }

    $stylesProp = new ReflectionProperty(\Dompdf\Css\StylesheetSpy::class, '_styles');
    $stylesProp->setAccessible(true);
    $styles = $stylesProp->getValue($css);

    $specMethod = new ReflectionMethod(\Dompdf\Css\StylesheetSpy::class, 'specificity');
    $specMethod->setAccessible(true);
    $xpathMethod = new ReflectionMethod(\Dompdf\Css\StylesheetSpy::class, 'selectorToXpath');
    $xpathMethod->setAccessible(true);

    $blobsProp = new ReflectionProperty(\Dompdf\Css\StylesheetSpy::class, '_blobs');
    $blobsProp->setAccessible(true);
    foreach (($blobsProp->getValue($css) ?? []) as $hash => $uri) {
        line("blob", $hash, $uri);
    }

    foreach ($styles as $selector => $selectorStyles) {
        foreach ($selectorStyles as $style) {
            $spec = sprintf('%08x', $specMethod->invoke($css, $selector, $style->get_origin()));
            $query = $xpathMethod->invoke($css, $selector, false);
            $queryStr = $query === null ? "-" : $query["query"];
            $pseudoStr = $query === null ? "-" : implode(",", array_keys($query["pseudo_elements"]));
            line("rule", $selector, (string) $style->get_origin(), $spec,
                mediaStr($style->get_media_queries()), $queryStr, $pseudoStr,
                declsStr($declsBySid[spl_object_id($style)] ?? []));
        }
    }

    foreach ($GLOBALS["__spy_calls"] as $call) {
        if ($call["ctx"] === "page") {
            line("page", $call["key"], declsStr($call["decls"]));
        }
    }

    foreach ($GLOBALS["__spy_ff"] as $ff) {
        line("ff", declsStr($declsBySid[$ff["sid"]] ?? []));
        foreach ($ff["sources"] as $source) {
            line("ffsrc", $source["uri"], $source["format"], $source["path"]);
        }
    }
}
