<?php

/**
 * Render an HTML file with the pinned dompdf, as the parity and benchmark reference.
 *
 * Usage: php render.php <input.html> <output.pdf> [--options=<json file>] [--runs=N]
 *
 * Options come from the JSON file (dompdf option names, e.g. {"dpi": 96}), or from <input>.json
 * beside the HTML if it exists. A "paper" key ([size, orientation]) calls setPaper(), and a "canvas" key lists
 * canvas calls made after rendering (["page_text", x, y, text, font, size, [r, g, b]] or
 * ["page_line", x1, y1, x2, y2, [r, g, b], width]). The font cache
 * defaults to reference/fonts, so runs don't write into vendor/. Prints timings as JSON: the first
 * run (cold), and the median and minimum of the rest (warm).
 */

require __DIR__ . '/vendor/autoload.php';

use Dompdf\Dompdf;
use Dompdf\Options;

$args = array_values(array_filter(array_slice($argv, 1), fn ($a) => !str_starts_with($a, '--')));
$flags = [];
foreach (array_slice($argv, 1) as $a) {
    if (preg_match('/^--([^=]+)=(.*)$/', $a, $m)) {
        $flags[$m[1]] = $m[2];
    }
}

if (count($args) < 2) {
    fwrite(STDERR, "Usage: php render.php <input.html> <output.pdf> [--options=file.json] [--runs=N]\n");
    exit(2);
}

[$input, $output] = $args;
$runs = max(1, (int) ($flags['runs'] ?? 1));
$optionsFile = $flags['options'] ?? (is_file(preg_replace('/\.html?$/', '', $input) . '.json') ? preg_replace('/\.html?$/', '', $input) . '.json' : null);
$config = $optionsFile ? json_decode(file_get_contents($optionsFile), true, flags: JSON_THROW_ON_ERROR) : [];

$paper = $config['paper'] ?? null;
$canvasOps = $config['canvas'] ?? [];
unset($config['paper'], $config['canvas']);

$fontDir = __DIR__ . '/fonts';
if (!is_dir($fontDir)) {
    mkdir($fontDir);
}
// The chroot is the nearest "fixtures" directory above the input (so fixtures can share assets), else the input's directory
$chroot = dirname(realpath($input));
for ($d = $chroot; dirname($d) !== $d; $d = dirname($d)) {
    if (basename($d) === 'fixtures') {
        $chroot = $d;
        break;
    }
}
$config += ['fontDir' => $fontDir, 'fontCache' => $fontDir, 'chroot' => $chroot];

$html = file_get_contents($input);
$times = [];
$pdf = '';

for ($i = 0; $i < $runs; $i++) {
    $start = hrtime(true);
    $dompdf = new Dompdf(new Options($config));
    $dompdf->setBasePath(dirname(realpath($input)) . DIRECTORY_SEPARATOR);
    if ($paper !== null) {
        $dompdf->setPaper(...$paper);
    }
    $dompdf->loadHtml($html);
    $dompdf->render();
    foreach ($canvasOps as $op) {
        $canvas = $dompdf->getCanvas();
        match ($op[0]) {
            'page_text' => $canvas->page_text($op[1], $op[2], $op[3], $dompdf->getFontMetrics()->getFont($op[4]), $op[5], $op[6]),
            'page_line' => $canvas->page_line($op[1], $op[2], $op[3], $op[4], $op[5], $op[6]),
        };
    }
    $pdf = $dompdf->output();
    $times[] = (hrtime(true) - $start) / 1e6;
}

file_put_contents($output, $pdf);

$warm = array_slice($times, 1) ?: $times;
sort($warm);
global $_dompdf_warnings;

echo json_encode([
    'first_ms' => round($times[0], 3),
    'median_ms' => round($warm[intdiv(count($warm), 2)], 3),
    'min_ms' => round($warm[0], 3),
    'runs' => $runs,
    'bytes' => strlen($pdf),
    'peak_mb' => round(memory_get_peak_usage() / 1048576, 1),
    'warnings' => array_values(array_unique($_dompdf_warnings ?? [])),
], JSON_UNESCAPED_SLASHES), "\n";
