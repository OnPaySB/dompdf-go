<?php

/**
 * Dumps the DOM dompdf builds for an HTML file, to compare with Go's html package.
 *
 * Usage: php dom.php <input.html>
 *
 * The dump is one node per line, two spaces of indentation per depth: "doc", "doctype",
 * "elem" with its attributes in DOM order, "text", "comment" and "pi". Fields after the
 * kind are separated by spaces; text values escape \\, \t, \n and \r.
 */

ini_set('display_errors', 'stderr');

require __DIR__ . '/vendor/autoload.php';

use Dompdf\Dompdf;

[$_, $input] = $argv;

$dompdf = new Dompdf();
$dompdf->loadHtml(file_get_contents($input));
$dom = $dompdf->getDom();

function esc($s)
{
    return str_replace(["\\", "\t", "\n", "\r"], ["\\\\", "\\t", "\\n", "\\r"], (string) $s);
}

function dump(DOMNode $node, $depth)
{
    $pad = str_repeat("  ", $depth);
    switch ($node->nodeType) {
        case XML_HTML_DOCUMENT_NODE:
        case XML_DOCUMENT_NODE:
            echo $pad, "doc\n";
            break;
        case XML_DOCUMENT_TYPE_NODE:
            echo $pad, "doctype ", esc($node->nodeName), " ", esc($node->publicId), " ", esc($node->systemId), "\n";
            break;
        case XML_ELEMENT_NODE:
            $line = $pad . "elem " . esc($node->nodeName);
            foreach ($node->attributes as $attr) {
                $line .= " " . esc($attr->nodeName) . "=" . esc($attr->nodeValue);
            }
            echo $line, "\n";
            break;
        case XML_TEXT_NODE:
            echo $pad, "text ", esc($node->nodeValue), "\n";
            break;
        case XML_COMMENT_NODE:
            echo $pad, "comment ", esc($node->nodeValue), "\n";
            break;
        case XML_PI_NODE:
            echo $pad, "pi ", esc($node->nodeName), " ", esc($node->nodeValue), "\n";
            break;
        case XML_CDATA_SECTION_NODE:
            echo $pad, "cdata ", esc($node->nodeValue), "\n";
            break;
        default:
            echo $pad, "other ", $node->nodeType, " ", esc($node->nodeName), "\n";
            break;
    }
    foreach ($node->childNodes as $child) {
        dump($child, $depth + 1);
    }
}

dump($dom, 0);
