<?php

/**
 * The PHP client corpus test: renders the OnPay templates through the client
 * (worker and CLI transports) and compares each PDF with the PHP reference
 * (reference/render.php) using the harness's normalised comparison
 * (go run ./harness/cmd/pdfdiff).
 *
 * Usage: php php/dompdf-go/tests/render-corpus.php [--filter substr] [--transport worker|cli|both]
 */

namespace Onpay\DompdfGo\Tests;

if (is_file(__DIR__ . '/../../../vendor/autoload.php')) {
    require __DIR__ . '/../../../vendor/autoload.php';
}

foreach (['helpers', 'Installer', 'Binary', 'Transport', 'ProcessTransport', 'WorkerTransport', 'Options', 'Paper', 'Canvas', 'FontMetrics', 'Dompdf'] as $file) {
    require_once __DIR__ . "/../src/{$file}.php";
}

use Onpay\DompdfGo\Dompdf;
use Onpay\DompdfGo\ProcessTransport;
use Onpay\DompdfGo\WorkerTransport;
use RecursiveDirectoryIterator;
use RecursiveIteratorIterator;

$root = dirname(__DIR__, 3);
$filter = 'fixtures/onpay/';
$transportMode = 'both';
foreach (array_slice($argv, 1) as $arg) {
    if (preg_match('/^--filter=(.*)$/', $arg, $m)) {
        $filter = $m[1];
    }

    if (preg_match('/^--transport=(.*)$/', $arg, $m)) {
        $transportMode = $m[1];
    }
}

$binary = getenv('DOMPDF_GO_BIN') ?: "{$root}/out/dompdf.exe";
if (!is_file($binary)) {
    $binary = "{$root}/out/dompdf";
}

if (!is_file($binary)) {
    fwrite(STDERR, "dompdf binary not found: build it with `go build -o out/dompdf ./cmd/dompdf`\n");
    exit(2);
}

// Find the fixtures to render.
$fixtures = [];
$it = new RecursiveIteratorIterator(new RecursiveDirectoryIterator("{$root}/fixtures"));
foreach ($it as $file) {
    if (!$file->isFile()) {
        continue;
    }

    $path = str_replace('\\', '/', $file->getPathname());
    if (!preg_match('/\.html?$/', $path)) {
        continue;
    }

    $rel = substr($path, strlen(str_replace('\\', '/', $root)) + 1);
    if (strpos($rel, $filter) === false) {
        continue;
    }

    $fixtures[] = $rel;
}

sort($fixtures);

if (!$fixtures) {
    fwrite(STDERR, "no fixtures match {$filter}\n");
    exit(2);
}

// The reference renderer and the comparator.
$renderPHP = function (string $fixture) use ($root): string {
    $out = "{$root}/out/client-ref/" . preg_replace('/\.html?$/', '.pdf', basename($fixture));
    @mkdir(dirname($out), 0777, true);
    $cmd = sprintf(
        'php -d zend_extension=opcache -d opcache.enable_cli=1 -d memory_limit=1G %s %s %s 2>&1',
        escapeshellarg("{$root}/reference/render.php"),
        escapeshellarg("{$root}/{$fixture}"),
        escapeshellarg($out)
    );
    exec($cmd, $output, $status);
    if ($status !== 0) {
        fwrite(STDERR, "reference render failed for {$fixture}:\n" . implode("\n", $output) . "\n");
        exit(2);
    }

    return $out;
};

$compare = function (string $expected, string $actual) use ($root): array {
    $cmd = sprintf(
        'go run ./harness/cmd/pdfdiff %s %s 2>&1',
        escapeshellarg($expected),
        escapeshellarg($actual)
    );
    exec('cd ' . escapeshellarg($root) . " && {$cmd}", $output, $status);

    return [$status === 0, implode("\n", $output)];
};

$renderVia = function (string $fixture, $transport) use ($root): string {
    $src = file_get_contents("{$root}/{$fixture}");
    $options = [];
    $json = preg_replace('/\.html?$/', '.json', "{$root}/{$fixture}");
    if (is_file($json)) {
        $options = json_decode(file_get_contents($json), true) ?: [];
    }

    $paper = $options['paper'] ?? null;
    $canvasOps = $options['canvas'] ?? [];
    unset($options['paper'], $options['canvas']);

    // render.php's harness defaults: the shared font cache and the fixtures
    // chroot, so both sides resolve fonts and resources the same way.
    $options += [
        'fontDir' => "{$root}/reference/fonts",
        'fontCache' => "{$root}/reference/fonts",
        'chroot' => ["{$root}/fixtures"],
    ];

    // The dompdf API, as render.php drives dompdf
    $dompdf = new Dompdf($options, $transport);
    $dompdf->setBasePath(dirname("{$root}/{$fixture}") . DIRECTORY_SEPARATOR);
    if ($paper !== null) {
        $dompdf->setPaper($paper[0], $paper[1] ?? 'portrait');
    }

    $dompdf->loadHtml($src);
    $dompdf->render();
    $canvas = $dompdf->getCanvas();
    foreach ($canvasOps as $op) {
        match ($op[0]) {
            'page_text' => $canvas->page_text($op[1], $op[2], $op[3], $dompdf->getFontMetrics()->getFont($op[4]), $op[5], $op[6]),
            'page_line' => $canvas->page_line($op[1], $op[2], $op[3], $op[4], $op[5], $op[6]),
        };
    }

    return $dompdf->output();
};

$failures = 0;
foreach ($fixtures as $fixture) {
    $expected = $renderPHP($fixture);
    $modes = $transportMode === 'both' ? ['worker', 'cli'] : [$transportMode];
    foreach ($modes as $mode) {
        $transport = $mode === 'worker'
            ? new WorkerTransport($binary)
            : new ProcessTransport($binary);
        $start = microtime(true);
        $pdf = $renderVia($fixture, $transport);
        $ms = (microtime(true) - $start) * 1000;
        if ($mode === 'worker') {
            $transport->close();
        }

        $out = "{$root}/out/client/{$mode}/" . preg_replace('/\.html?$/', '.pdf', basename($fixture));
        @mkdir(dirname($out), 0777, true);
        file_put_contents($out, $pdf);

        [$ok, $report] = $compare($expected, $out);
        printf("%-50s %-6s %s (%.0f ms)\n", $fixture, $mode, $ok ? 'pass' : 'FAIL', $ms);
        if (!$ok) {
            $failures++;
            echo '  ' . str_replace("\n", "\n  ", substr($report, 0, 600)) . "\n";
        }
    }
}

printf("\n%d fixture renders, %d failures\n", count($fixtures) * count($modes), $failures);
exit($failures ? 1 : 0);
