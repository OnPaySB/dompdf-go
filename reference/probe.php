<?php

/**
 * Probe for porting: shows masterminds/html5's DOM, its saveHTML output, and the DOM after
 * dompdf's libxml reparse, for one input file.
 *
 * Usage: php probe.php <input.html>
 */

ini_set('display_errors', 'stderr');

require __DIR__ . '/vendor/autoload.php';

use Masterminds\HTML5;

[$_, $input] = $argv;
$str = file_get_contents($input);

$html5 = new HTML5(["encoding" => "UTF-8", "disable_html_ns" => true]);
$dom = $html5->loadHTML($str);

function dump(DOMNode $node, $depth)
{
    $pad = str_repeat("  ", $depth);
    switch ($node->nodeType) {
        case XML_HTML_DOCUMENT_NODE:
        case XML_DOCUMENT_NODE:
            echo $pad, "doc\n";
            break;
        case XML_DOCUMENT_TYPE_NODE:
            echo $pad, "doctype ", $node->nodeName, " [", $node->publicId, "] [", $node->systemId, "]\n";
            break;
        case XML_ELEMENT_NODE:
            $line = $pad . "elem " . $node->nodeName;
            foreach ($node->attributes as $attr) {
                $line .= " " . $attr->nodeName . "=" . $attr->nodeValue;
            }
            echo $line, "\n";
            break;
        case XML_TEXT_NODE:
            echo $pad, "text ", var_export($node->nodeValue, true), "\n";
            break;
        case XML_COMMENT_NODE:
            echo $pad, "comment ", var_export($node->nodeValue, true), "\n";
            break;
        case XML_PI_NODE:
            echo $pad, "pi ", $node->nodeName, " ", var_export($node->nodeValue, true), "\n";
            break;
        default:
            echo $pad, "other ", $node->nodeType, " ", $node->nodeName, "\n";
            break;
    }
    foreach ($node->childNodes as $child) {
        dump($child, $depth + 1);
    }
}

echo "=== masterminds DOM\n";
dump($dom, 0);
echo "=== masterminds saveHTML\n";
$ser = $html5->saveHTML($dom);
echo $ser, "\n";
echo "=== libxml reparse DOM\n";
$doc = new DOMDocument("1.0", "UTF-8");
$doc->preserveWhiteSpace = true;
$doc->loadHTML($ser, LIBXML_NOWARNING | LIBXML_NOERROR);
dump($doc, 0);
