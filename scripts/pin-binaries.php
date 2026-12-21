<?php

/**
 * Pins the binaries of a release in php/dompdf-go/src/Release.php: the version
 * and the SHA-256 of each, checked against the files beside SHA256SUMS.
 *
 * Usage: php scripts/pin-binaries.php v0.1.0 [dist]
 */
$version = ltrim($argv[1] ?? '', 'v');
$dist = rtrim($argv[2] ?? dirname(__DIR__) . '/dist', '/\\');
if (!preg_match('/^\d+\.\d+\.\d+(-[0-9A-Za-z.]+)?$/', $version)) {
    fwrite(STDERR, "usage: php scripts/pin-binaries.php v0.1.0 [dist]\n");
    exit(2);
}

$lines = @file("{$dist}/SHA256SUMS", FILE_IGNORE_NEW_LINES | FILE_SKIP_EMPTY_LINES);
if (!$lines) {
    fwrite(STDERR, "cannot read {$dist}/SHA256SUMS\n");
    exit(1);
}

$binaries = '';
foreach ($lines as $line) {
    if (!preg_match('/^([0-9a-f]{64}) [ *]dompdf-go-([a-z0-9]+-[a-z0-9]+)(\.exe)?$/', $line, $m)) {
        fwrite(STDERR, "unexpected line in SHA256SUMS: {$line}\n");
        exit(1);
    }

    $file = "{$dist}/dompdf-go-{$m[2]}" . ($m[3] ?? '');
    if (!is_file($file) || hash_file('sha256', $file) !== $m[1]) {
        fwrite(STDERR, "{$file} is missing or does not match SHA256SUMS\n");
        exit(1);
    }

    $binaries .= "        '{$m[2]}' => '{$m[1]}',\n";
}

$target = dirname(__DIR__) . '/php/dompdf-go/src/Release.php';
$source = file_get_contents($target);
$source = preg_replace("/(VERSION = ')[^']*(')/", '${1}' . $version . '${2}', $source, 1, $versions);
$source = preg_replace('/(BINARIES = \[\R).*?(    \];)/s', '${1}' . $binaries . '${2}', $source, 1, $lists);
if ($versions !== 1 || $lists !== 1) {
    fwrite(STDERR, "cannot find VERSION and BINARIES in {$target}\n");
    exit(1);
}

file_put_contents($target, $source);
echo 'pinned ' . count($lines) . " binaries of {$version}\n";
