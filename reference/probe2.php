<?php

/**
 * Probe for porting: runs small inputs through masterminds/html5 alone and through the
 * libxml reparse, to pin down each stage's quirks.
 *
 * Usage: php probe2.php
 */

ini_set('display_errors', 'stderr');

require __DIR__ . '/vendor/autoload.php';

use Masterminds\HTML5;

$inputs = [
    "text-p" => '<html><body>A<p>b</p></body></html>',
    "text-p-nobody" => '<html>A<p>b</p></html>',
    "text-div" => '<html><body>A<div>b</div></body></html>',
    "text-only" => '<html><body>A B</body></html>',
    "text-between-p" => '<html><body><p>a</p>A<p>b</p></body></html>',
    "text-table" => '<html><body>A<table><tr><td>x</td></tr></table></body></html>',
    "xmlns" => '<html xmlns="http://www.w3.org/1999/xhtml"><head></head><body><p>x</p></body></html>',
    "noscript" => '<html><body><noscript><p>x</p></noscript></body></html>',
    "template" => '<html><body><template><p>x</p></template></body></html>',
    "entities" => '<html><body><p>&amp;&nbsp;&#65;&#x42;&notanentity;&amp</p></body></html>',
    "attr-quotes" => '<html><body><p title="a&quot;b&amp;c" data-x=\'y\'>x</p></body></html>',
    "comment-pi" => '<html><body><!-- c --><p>a</p></body></html>',
    "two-bodies" => '<html><body>a</body><body>b</body></html>',
    "head-text" => '<html><head>t</head><body>b</body></html>',
    "table-text" => '<html><body><table>loose<tr><td>x</td></tr></table></body></html>',
    "case-tags" => '<HTML><BODY><P CLASS="X">x</P></BODY></HTML>',
    "implied-nested" => '<html><body><ul><li>one<li>two</ul><dl><dt>t<dd>d</dl><p>x<p>y</body></html>',
    "whitespace" => '<html><body> <p> a </p> <div> b </div> </body></html>',
    "script-content" => '<html><body><script>if (a < b) x()</script><p>x</p></body></html>',
    "textarea-title" => '<html><head><title>a &amp; b</title></head><body><textarea>x &amp; y</textarea></body></html>',
];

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
                $line .= " " . $attr->nodeName . "=" . var_export($attr->nodeValue, true);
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

foreach ($inputs as $name => $input) {
    echo "########## $name\n";
    echo "--- input: ", var_export($input, true), "\n";

    $html5 = new HTML5(["encoding" => "UTF-8", "disable_html_ns" => true]);
    $dom = $html5->loadHTML($input);
    echo "--- masterminds DOM\n";
    dump($dom, 0);
    $ser = $html5->saveHTML($dom);
    echo "--- masterminds saveHTML: ", var_export($ser, true), "\n";

    $doc = new DOMDocument("1.0", "UTF-8");
    $doc->preserveWhiteSpace = true;
    $doc->loadHTML($ser, LIBXML_NOWARNING | LIBXML_NOERROR);
    echo "--- libxml DOM\n";
    dump($doc, 0);
}
