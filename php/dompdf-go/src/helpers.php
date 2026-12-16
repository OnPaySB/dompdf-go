<?php

namespace Onpay\DompdfGo;

/**
 * Helpers shared by the client classes.
 */

/**
 * Builds a Content-Disposition header value (Dompdf\Helpers::
 * buildContentDispositionHeader: an ISO-8859-1 fallback name and an RFC 5987
 * filename* when the name is not representable in it).
 */
function contentDisposition(string $disposition, string $filename): string
{
    $fallback = preg_replace('/[^\x20-\x7E]/', '?', $filename);
    $fallback = str_replace('"', '', $fallback);
    $encoded = rawurlencode($filename);
    $encoded = preg_replace_callback('/%[0-9A-F]{2}/', function ($m) {
        return $m[0];
    }, $encoded);
    // encodeURI leaves -_.!~*'() alone; rawurlencode escapes them: undo that.
    $encoded = strtr($encoded, [
        '%2D' => '-', '%5F' => '_', '%2E' => '.', '%21' => '!', '%7E' => '~',
        '%2A' => '*', '%27' => "'", '%28' => '(', '%29' => ')',
    ]);
    $header = $disposition . '; filename="' . $fallback . '"';
    if ($fallback !== $filename) {
        $header .= "; filename*=UTF-8''" . $encoded;
    }

    return $header;
}
