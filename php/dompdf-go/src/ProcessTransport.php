<?php

namespace Onpay\DompdfGo;

use RuntimeException;

/**
 * One-shot transport: renders each document by spawning `dompdf render` with
 * the HTML on stdin, the rest of the request in a JSON file (--request) and
 * the PDF on stdout. It doesn't report warnings; the worker does.
 */
class ProcessTransport implements Transport
{
    /**
     * Path of the dompdf binary.
     */
    protected string $binary;

    public function __construct(string|null $binary = null, protected array $flags = [])
    {
        $this->binary = $binary ?? (getenv('DOMPDF_GO_BIN') ?: 'dompdf');
    }

    public function render(array $request): array
    {
        $html = $request['html'] ?? '';
        unset($request['html'], $request['resources']);
        if (($request['options'] ?? []) === []) {
            $request['options'] = (object) [];
        }

        $requestFile = tempnam(sys_get_temp_dir(), 'dompdf-go-');
        if ($requestFile === false) {
            throw new RuntimeException('failed to create the request file');
        }

        try {
            file_put_contents($requestFile, json_encode($request, JSON_THROW_ON_ERROR | JSON_UNESCAPED_SLASHES));

            $args = array_merge([$this->binary, 'render', '--stdin', '--request=' . $requestFile, '-o', '-'], $this->flags);
            $spec = [
                0 => ['pipe', 'r'],
                1 => ['pipe', 'w'],
                2 => ['pipe', 'w'],
            ];
            $proc = proc_open($args, $spec, $pipes);
            if (!is_resource($proc)) {
                throw new RuntimeException('failed to start ' . $this->binary);
            }

            fwrite($pipes[0], $html);
            fclose($pipes[0]);
            $pdf = stream_get_contents($pipes[1]);
            fclose($pipes[1]);
            $stderr = stream_get_contents($pipes[2]);
            fclose($pipes[2]);
            $status = proc_close($proc);
        } finally {
            @unlink($requestFile);
        }

        if ($status !== 0) {
            throw new RuntimeException(trim($stderr) ?: "dompdf exited with {$status}");
        }

        return ['pdf' => $pdf, 'warnings' => []];
    }
}
