<?php

/**
 * Dumps the element sets DOMXPath returns for selectorToXpath's queries, to
 * compare with Go's css matcher (the M7 "Selector matching" task).
 *
 * Usage: php match.php <manifest.json>
 *
 * The manifest lists fixtures with the selectors to run on each:
 * [{"html": <path to the fixture>, "selectors": ["sel", ...]}, ...]. Each
 * fixture is loaded exactly as Dompdf::loadHtml loads it; for every selector
 * both selectorToXpath passes are run (firstPass true and false, as
 * Stylesheet::apply_styles does) and each query is evaluated with DOMXPath over
 * the fixture DOM.
 *
 * The dump is one record per line, fields separated by tabs (escaped with \\,
 * \t, \n, \r and \x1e, \x1f for the embedded separators):
 *   fixture <name>
 *   sel <selector> <query1> <matches1> <query2> <matches2>
 * Query fields hold the XPath query, or "none" where selectorToXpath returns
 * null. Match fields hold the matched elements as their document-order element
 * index (0-based among element nodes) with their tag names ("3:div,7:p"), the
 * empty field for no matches, "none" where selectorToXpath returns null and
 * "invalid" where DOMXPath::query returns false (as apply_styles treats it:
 * the rule matches nothing).
 */

ini_set('display_errors', 'stderr');

require __DIR__ . '/vendor/autoload.php';

use Dompdf\Dompdf;

$args = array_values(array_filter(array_slice($argv, 1), fn ($a) => !str_starts_with($a, '--')));
if (count($args) < 1) {
    fwrite(STDERR, "Usage: php match.php <manifest.json>\n");
    exit(2);
}
$manifestPath = $args[0];

$manifest = json_decode(file_get_contents($manifestPath), true, flags: JSON_THROW_ON_ERROR);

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

foreach ($manifest as $job) {
    $dompdf = new Dompdf();
    $dompdf->loadHtml(file_get_contents($job["html"]));
    $doc = $dompdf->getDom();
    $xp = new DOMXPath($doc);

    $css = new \Dompdf\Css\Stylesheet($dompdf);
    $xpathMethod = new ReflectionMethod(\Dompdf\Css\Stylesheet::class, 'selectorToXpath');
    $xpathMethod->setAccessible(true);

    // Element numbering: 0-based among element nodes in document order.
    $index = new SplObjectStorage();
    $names = [];
    $i = 0;
    foreach ($xp->query('//*') as $node) {
        $index[$node] = $i;
        $names[] = $node->nodeName;
        $i++;
    }

    line("fixture", $job["name"]);

    foreach ($job["selectors"] as $selector) {
        try {
            $q1 = $xpathMethod->invoke($css, $selector, true);
            $q2 = $xpathMethod->invoke($css, $selector, false);
        } catch (Throwable $e) {
            line("sel", $selector, "error", "error", "error", "error");
            continue;
        }
        if ($q1 === null || $q2 === null) {
            line("sel", $selector, "none", "none", "none", "none");
            continue;
        }

        $fields = ["sel", $selector];
        foreach ([$q1, $q2] as $q) {
            $nodes = @$xp->query($q["query"]);
            if ($nodes === false) {
                $fields[] = $q["query"];
                $fields[] = "invalid";
                continue;
            }
            $matched = [];
            foreach ($nodes as $node) {
                // Only DOMElements get styles
                if (!($node instanceof DOMElement)) {
                    continue;
                }
                $matched[] = $index[$node] . ":" . $names[$index[$node]];
            }
            $fields[] = $q["query"];
            $fields[] = implode(",", $matched);
        }
        line(...$fields);
    }
}
