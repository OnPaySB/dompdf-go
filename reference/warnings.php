<?php

/**
 * Renders an HTML file with the pinned dompdf and prints its $_dompdf_warnings
 * as JSON, raw and in recording order (unlike render.php, which uniques them),
 * for the M16 warnings parity check.
 *
 * Usage: php warnings.php <input.html>
 *
 * Options come from <input>.json beside the HTML (dompdf option names, plus
 * "paper" and "canvas", as render.php reads them).
 */

require __DIR__ . '/vendor/autoload.php';

use Dompdf\Dompdf;
use Dompdf\Options;

if ($argc < 2) {
    fwrite(STDERR, "Usage: php warnings.php <input.html>\n");
    exit(2);
}
$input = $argv[1];

$configFile = preg_replace('/\.html?$/', '', $input) . '.json';
$config = is_file($configFile) ? json_decode(file_get_contents($configFile), true, flags: JSON_THROW_ON_ERROR) : [];
$paper = $config['paper'] ?? null;
unset($config['paper'], $config['canvas']);

$fontDir = __DIR__ . '/fonts';
if (!is_dir($fontDir)) {
    mkdir($fontDir);
}
$chroot = dirname(realpath($input));
for ($d = $chroot; dirname($d) !== $d; $d = dirname($d)) {
    if (basename($d) === 'fixtures') {
        $chroot = $d;
        break;
    }
}
$config += ['fontDir' => $fontDir, 'fontCache' => $fontDir, 'chroot' => $chroot];

$dompdf = new Dompdf(new Options($config));
$dompdf->setBasePath(dirname(realpath($input)) . DIRECTORY_SEPARATOR);
if ($paper !== null) {
    $dompdf->setPaper(...$paper);
}
$dompdf->loadHtml(file_get_contents($input));
$dompdf->render();
$dompdf->output();

global $_dompdf_warnings;
echo json_encode(['warnings' => $_dompdf_warnings ?? []], JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE), "\n";
