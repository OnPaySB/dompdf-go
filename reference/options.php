<?php

/**
 * Dumps the Options.php behaviour M16 covers, to compare with Go's dompdf.Options:
 * every option's default value (in Options.php's declaration order), the effect of
 * every setter on a fresh Options (including the artifact path validation and the
 * setImageByteSizeLimit quirks), the set()/get() key mapping with the enable*
 * aliases, and the validate* rule results.
 *
 * Usage: php options.php <rootDir> (run with the harness PHP flags, so
 * memory_limit is the ini value the constructor reads)
 *
 * The dump is one record per line, tab-separated fields with \\, \t, \n, \r
 * escapes (as reference/metrics.php). Values are typed ("int 5", "float 5.0",
 * "string x", "bool true", "null", "array [...]", "map {...}", "callable name").
 * The isPhpEnabled setter cases print "rejected": dompdf-go rejects the option
 * (PLAN.md's out-of-scope note), and the matrix encodes that as the contract.
 */

ini_set('display_errors', 'stderr');

require __DIR__ . '/vendor/autoload.php';

use Dompdf\Options;

$args = array_values(array_filter(array_slice($argv, 1), fn ($a) => !str_starts_with($a, '--')));
[$rootDir] = $args;

function esc($s)
{
    return str_replace(["\\", "\t", "\n", "\r"], ["\\\\", "\\t", "\\n", "\\r"], (string) $s);
}

function line(...$fields)
{
    echo implode("\t", array_map('esc', $fields)), "\n";
}

// The value formats of the dump; harness/cmd/optionscheck mirrors them.
function fmtfloat($v)
{
    return var_export($v, true);
}

function fmtcallable($v)
{
    if (is_array($v) && count($v) === 2 && is_string($v[1])) {
        return "callable " . $v[1];
    }
    return "callable custom";
}

function fmtv($v)
{
    if (is_null($v)) {
        return "null";
    }
    if (is_bool($v)) {
        return "bool " . ($v ? "true" : "false");
    }
    if (is_int($v)) {
        return "int " . $v;
    }
    if (is_float($v)) {
        return "float " . fmtfloat($v);
    }
    if (is_string($v)) {
        return "string " . esc($v);
    }
    if ($v instanceof \Closure) {
        return "callable custom";
    }
    if (is_array($v) && count($v) === 2 && is_string($v[1]) && is_object($v[0])) {
        return "callable " . $v[1];
    }
    if (is_resource($v)) {
        // the HTTP context is the only resource-valued option
        return fmtv(stream_context_get_options($v));
    }
    if (is_array($v)) {
        if (count($v) === 0 || array_keys($v) === range(0, count($v) - 1)) {
            $parts = [];
            foreach ($v as $item) {
                $parts[] = fmtv($item);
            }
            return "array [" . implode(", ", $parts) . "]";
        }
        $keys = array_keys($v);
        sort($keys);
        $parts = [];
        foreach ($keys as $k) {
            $parts[] = esc($k) . ": " . fmtv($v[$k]);
        }
        return "map {" . implode(", ", $parts) . "}";
    }
    if (is_callable($v)) {
        return fmtcallable($v);
    }
    return "resource";
}

// The option names in Options.php's declaration order
$names = [
    "rootDir", "tempDir", "fontDir", "fontCache", "chroot", "allowedProtocols",
    "artifactPathValidation", "logOutputFile", "defaultMediaType", "defaultPaperSize",
    "defaultPaperOrientation", "defaultFont", "dpi", "fontHeightRatio", "imageByteSizeLimit",
    "isPhpEnabled", "isRemoteEnabled", "allowedRemoteHosts", "isPdfAEnabled",
    "isJavascriptEnabled", "isHtml5ParserEnabled", "isFontSubsettingEnabled",
    "debugPng", "debugKeepTemp", "debugCss", "debugLayout", "debugLayoutLines",
    "debugLayoutBlocks", "debugLayoutInline", "debugLayoutPaddingBox",
    "pdfBackend", "pdflibLicense", "httpContext",
];

function dumpState($tag, $id, Options $o, $names)
{
    foreach ($names as $name) {
        line("get", $tag, $id, $name, fmtv($o->get($name)));
    }
}

// Defaults, in declaration order
$options = new Options();
foreach ($names as $name) {
    line("default", $name, fmtv($options->get($name)));
}
line("default", "memoryLimit", fmtv(ini_get('memory_limit')));

// One case per setter behaviour: a fresh Options, the calls, the full state
$cases = [
    "root_dir" => function ($o) {
        $o->setRootDir("D:/alt/root");
    },
    "root_dir_phar" => function ($o) {
        $o->setRootDir("phar://x");
    },
    "temp_dir" => function ($o) {
        $o->setTempDir("D:/alt/tmp");
    },
    "temp_dir_phar" => function ($o) {
        $o->setTempDir("phar://tmp");
    },
    "font_dir_phar" => function ($o) {
        $o->setFontDir("phar://fonts");
    },
    "font_cache_phar" => function ($o) {
        $o->setFontCache("phar://cache");
    },
    "log_output_file" => function ($o) {
        $o->setLogOutputFile("D:/logs/x.log");
    },
    "log_output_phar" => function ($o) {
        $o->setLogOutputFile("phar://log");
    },
    "chroot_array" => function ($o) {
        $o->setChroot(["/a", "/b"]);
    },
    "chroot_string" => function ($o) {
        $o->setChroot("/a,/b");
    },
    "chroot_empty_string" => function ($o) {
        $o->setChroot("");
    },
    "default_font" => function ($o) {
        $o->setDefaultFont("helvetica");
    },
    "default_font_empty" => function ($o) {
        $o->setDefaultFont("");
    },
    "default_font_spaces" => function ($o) {
        $o->setDefaultFont("  ");
    },
    "default_font_keeps" => function ($o) {
        $o->setDefaultFont(" serif ");
    },
    "default_media_type" => function ($o) {
        $o->setDefaultMediaType("print");
    },
    "paper_size_string" => function ($o) {
        $o->setDefaultPaperSize("a4");
    },
    "paper_size_array" => function ($o) {
        $o->setDefaultPaperSize([595.28, 841.89]);
    },
    "paper_orientation" => function ($o) {
        $o->setDefaultPaperOrientation("landscape");
    },
    "dpi" => function ($o) {
        $o->setDpi(72);
    },
    "font_height_ratio" => function ($o) {
        $o->setFontHeightRatio(1.3);
    },
    "limit_128M" => function ($o) {
        $o->setImageByteSizeLimit("128M");
    },
    "limit_512K" => function ($o) {
        $o->setImageByteSizeLimit("512K");
    },
    "limit_2G" => function ($o) {
        $o->setImageByteSizeLimit("2G");
    },
    "limit_128m" => function ($o) {
        $o->setImageByteSizeLimit("128m");
    },
    "limit_12.5M" => function ($o) {
        $o->setImageByteSizeLimit("12.5M");
    },
    "limit_abc" => function ($o) {
        $o->setImageByteSizeLimit("abc");
    },
    "limit_0" => function ($o) {
        $o->setImageByteSizeLimit("0");
    },
    "limit_neg" => function ($o) {
        $o->setImageByteSizeLimit("-1");
    },
    "limit_5.0" => function ($o) {
        $o->setImageByteSizeLimit("5.0");
    },
    "limit_1e3" => function ($o) {
        $o->setImageByteSizeLimit("1e3");
    },
    "limit_space5" => function ($o) {
        $o->setImageByteSizeLimit(" 5");
    },
    "limit_hex" => function ($o) {
        $o->setImageByteSizeLimit("0x10");
    },
    "limit_int" => function ($o) {
        $o->setImageByteSizeLimit(1234);
    },
    "limit_float" => function ($o) {
        $o->setImageByteSizeLimit(5.0);
    },
    "limit_null" => function ($o) {
        $o->setImageByteSizeLimit(null);
    },
    "limit_string_after" => function ($o) {
        $o->setImageByteSizeLimit("5.0");
        $o->setImageByteSizeLimit("0x10");
    },
    "subsetting_off" => function ($o) {
        $o->setIsFontSubsettingEnabled(false);
    },
    "html5_parser_off" => function ($o) {
        $o->setIsHtml5ParserEnabled(false);
    },
    "javascript_off" => function ($o) {
        $o->setIsJavascriptEnabled(false);
    },
    "remote_on" => function ($o) {
        $o->setIsRemoteEnabled(true);
    },
    "hosts_null" => function ($o) {
        $o->setIsRemoteEnabled(true);
        $o->setAllowedRemoteHosts(["Example.COM", "X.Y"]);
        $o->setAllowedRemoteHosts(null);
    },
    "hosts_list" => function ($o) {
        $o->setAllowedRemoteHosts(["Example.COM", "X.Y"]);
    },
    "hosts_empty" => function ($o) {
        $o->setAllowedRemoteHosts([]);
    },
    "pdfa_on" => function ($o) {
        $o->setIsPdfAEnabled(true);
    },
    "debug_all_off" => function ($o) {
        $o->setDebugPng(true);
        $o->setDebugKeepTemp(true);
        $o->setDebugCss(true);
        $o->setDebugPng(false);
        $o->setDebugKeepTemp(false);
        $o->setDebugCss(false);
        $o->setDebugLayout(false);
        $o->setDebugLayoutLines(false);
        $o->setDebugLayoutBlocks(false);
        $o->setDebugLayoutInline(false);
        $o->setDebugLayoutPaddingBox(false);
    },
    "debug_layout_boxes" => function ($o) {
        $o->setDebugLayout(true);
        $o->setDebugLayoutLines(false);
    },
    "pdf_backend" => function ($o) {
        $o->setPdfBackend("GD");
    },
    "pdflib_license" => function ($o) {
        $o->setPdflibLicense("key");
    },
    "http_context" => function ($o) {
        $o->setHttpContext(["http" => ["follow_location" => true, "timeout" => 5]]);
    },
    "protocols_list" => function ($o) {
        $o->setAllowedProtocols(["data://", "file://"]);
    },
    "protocols_map" => function ($o) {
        $o->setAllowedProtocols(['phar://' => ['rules' => []], 'ftp://' => [], 'file://']);
    },
    "protocols_rules" => function ($o) {
        $o->setAllowedProtocols(["file://" => ["rules" => [[$o, "validateLocalUri"], [$o, "validatePharUri"]]]]);
    },
    "protocols_add_phar" => function ($o) {
        $o->addAllowedProtocol("phar://");
    },
    "artifact_null" => function ($o) {
        $o->setArtifactPathValidation(null);
        $o->setFontDir("phar://fonts");
    },
    "artifact_custom" => function ($o) {
        $o->setArtifactPathValidation(function ($path, $option) {
            return $option !== "fontCache";
        });
        $o->setFontDir("D:/fonts");
        $o->setFontCache("D:/cache");
    },
    "artifact_custom_strict" => function ($o) {
        $o->setArtifactPathValidation(function ($path, $option) {
            return true;
        });
        $o->setFontDir("D:/fonts");
    },
    "set_snake" => function ($o) {
        $o->set(['default_font' => 'helvetica', 'dpi' => 72]);
    },
    "set_camel" => function ($o) {
        $o->set(['defaultFont' => 'arial']);
    },
    "set_upper" => function ($o) {
        $o->set(['DEFAULT_FONT' => 'x']);
    },
    "set_spaces" => function ($o) {
        $o->set(['default font' => 'arial']);
    },
    "set_image_memory_limit" => function ($o) {
        $o->set(['image_memory_limit' => '1M']);
    },
    "set_enable_remote" => function ($o) {
        $o->set(['enable_remote' => true]);
    },
    "set_enable_javascript" => function ($o) {
        $o->set(['enable_javascript' => false]);
    },
    "set_enable_html5_parser" => function ($o) {
        $o->set(['enable_html5_parser' => false]);
    },
    "set_enable_font_subsetting" => function ($o) {
        $o->set(['enable_font_subsetting' => false]);
    },
    "set_enable_pdfa_lower" => function ($o) {
        $o->set(['enable_pdfa' => true]);
    },
    "set_enablePdfA" => function ($o) {
        $o->set(['enablePdfA' => true]);
    },
    "set_unknown" => function ($o) {
        $o->set(['foo_bar' => 1]);
    },
    "set_allowed_protocols" => function ($o) {
        $o->set(['allowed_protocols' => ['ftp://' => ['rules' => []]]]);
    },
    "set_chroot_string" => function ($o) {
        $o->set(['chroot' => '/a,/b']);
    },
    "set_paper_array" => function ($o) {
        $o->set(['default_paper_size' => [595.28, 841.89], 'default_paper_orientation' => 'landscape']);
    },
];

foreach ($cases as $id => $fn) {
    $o = new Options();
    $fn($o);
    line("case", $id);
    dumpState("case", $id, $o, $names);
}

// isPhpEnabled is rejected by dompdf-go, so the cases print the contract
foreach ([
    "set_is_php_enabled" => ['is_php_enabled' => true],
    "set_isPhpEnabled" => ['isPhpEnabled' => true],
    "set_enable_php" => ['enable_php' => true],
    "set_is_php_enabled_false" => ['isPhpEnabled' => false],
] as $id => $attrs) {
    line("case", $id, "rejected");
}

// get() on fresh options: the key mapping and its aliases
$o = new Options();
$o->set(['default_font' => 'helvetica', 'dpi' => 72, 'enable_remote' => true]);
foreach ([
    "default_font", "defaultFont", "DEFAULT_FONT", "default font", "dpi", "enable_remote",
    "enable_php", "enablePdfA", "enable_pdfa", "image_memory_limit", "image_byte_size_limit",
    "foo", "chroot", "get_chroot", "rootDir", "debug_layout_lines", "httpContext",
] as $key) {
    line("map", $key, fmtv($o->get($key)));
}
line("map", "two_arg_set", "skipped");

// the validate* rules
$o = new Options();
foreach (["", "/tmp/x", "phar://x.phar/y", "PHAR://a", "http://user@:80", ":", "C:/temp/x", "ftp://x", "notaurl", "a://", "//x", "http://a:99999/x"] as $uri) {
    line("validate", "validateArtifactPath", $uri, fmtv($o->validateArtifactPath($uri, "x")));
}
$existing = $rootDir . "/lib/fonts/DejaVuSans.ttf";
$missing = $rootDir . "/lib/fonts/missing.ttf";
$outside = dirname($rootDir, 3) . DIRECTORY_SEPARATOR . "composer.json";
foreach (["", "file://" . $existing, $existing, $missing, $outside] as $uri) {
    line("validate", "validateLocalUri", $uri, fmtv($o->validateLocalUri($uri)));
}
foreach (["phar://a.phar/b", "noext", "xx.phar", "abcdefghij"] as $uri) {
    line("validate", "validatePharUri", $uri, fmtv($o->validatePharUri($uri)));
}
foreach (["http://x/", "notaurl"] as $uri) {
    line("validate", "validateRemoteUri_disabled", $uri, fmtv($o->validateRemoteUri($uri)));
}
$o->setIsRemoteEnabled(true);
foreach (["http://x/", "notaurl", "//example.com/x"] as $uri) {
    line("validate", "validateRemoteUri_open", $uri, fmtv($o->validateRemoteUri($uri)));
}
$o->setAllowedRemoteHosts(["Example.COM"]);
foreach (["http://user@EXAMPLE.com:80/x", "http://other.com/x", "notaurl", "//example.com/x", "http://[::1]/x", "http://EXAMPLE.com.evil/x"] as $uri) {
    line("validate", "validateRemoteUri_hosts", $uri, fmtv($o->validateRemoteUri($uri)));
}
