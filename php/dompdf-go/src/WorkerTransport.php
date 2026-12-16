<?php

namespace Onpay\DompdfGo;

use RuntimeException;
use Throwable;

/**
 * Worker transport: drives a long-running `dompdf worker` process over the
 * length-prefixed JSON protocol (see cmd/dompdf/worker.go for the spec).
 *
 * Documents render concurrently on the worker; responses are matched by their
 * request id. With a resource provider set, render requests ask the client for
 * every resource (images, stylesheets) instead of letting the worker read its
 * own filesystem.
 */
class WorkerTransport implements Transport
{
    /** @var resource */
    protected $proc;

    /** @var resource */
    protected $stdin;

    /** @var resource */
    protected $stdout;

    /** @var string path of the dompdf binary */
    protected $binary;

    /** @var array extra flags for the worker */
    protected $flags;

    /** @var callable|null function (string): ?array{status:int,data:string} */
    protected $resourceProvider;

    /** @var int */
    protected $nextId = 1;

    /** @var array<int, callable> pending render callbacks keyed by request id */
    protected $pending = [];

    public function __construct(string|null $binary = null, array $flags = [], callable|null $resourceProvider = null)
    {
        $this->binary = $binary ?? (getenv('DOMPDF_GO_BIN') ?: 'dompdf');
        $this->flags = $flags;
        $this->resourceProvider = $resourceProvider;
        $this->start();
    }

    /**
     * Starts the worker process and waits for its ready message.
     */
    protected function start(): void
    {
        $spec = [
            0 => ['pipe', 'r'],
            1 => ['pipe', 'w'],
            2 => ['pipe', 'w'],
        ];
        $args = array_merge([$this->binary, 'worker'], $this->flags);
        $this->proc = proc_open($args, $spec, $pipes);
        if (!is_resource($this->proc)) {
            throw new RuntimeException('failed to start ' . $this->binary);
        }

        $this->stdin = $pipes[0];
        $this->stdout = $pipes[1];
        $ready = $this->readFrame();
        if (($ready['type'] ?? '') !== 'ready') {
            throw new RuntimeException('worker did not become ready: ' . json_encode($ready));
        }
    }

    /**
     * Renders one document, pumping protocol messages until its result comes.
     */
    public function render(array $request): array
    {
        $id = $this->nextId++;
        $message = ['type' => 'render', 'id' => $id] + $request;
        $message['html'] ??= '';
        if (($message['options'] ?? []) === []) {
            $message['options'] = (object) [];
        }

        if ($this->resourceProvider !== null) {
            $message['resources'] = 'callback';
        }

        $this->writeFrame($message);

        while (true) {
            $msg = $this->readFrame();
            switch ($msg['type'] ?? '') {
                case 'resource':
                    $this->serveResource($msg);
                    break;
                case 'result':
                    if (($msg['id'] ?? null) == $id) {
                        $pdf = base64_decode($msg['pdf'] ?? '', true);
                        if ($pdf === false) {
                            throw new RuntimeException('bad base64 in worker result');
                        }

                        return [
                            'pdf' => $pdf,
                            'warnings' => $msg['warnings'] ?? [],
                            'ms' => $msg['ms'] ?? 0.0,
                        ];
                    }

                    break;
                case 'error':
                    if (($msg['id'] ?? null) == $id) {
                        throw new RuntimeException($msg['message'] ?? 'worker error');
                    }

                    break;
                default:
                    break;
            }
        }
    }

    /**
     * Answers a worker resource request through the provider.
     */
    protected function serveResource(array $msg): void
    {
        $response = ['type' => 'resource', 'id' => $msg['id'] ?? null, 'url' => $msg['url'] ?? ''];
        $provided = null;
        if ($this->resourceProvider !== null) {
            $provided = call_user_func($this->resourceProvider, $msg['url'] ?? '');
        }

        if ($provided !== null && isset($provided['status'])) {
            $response['status'] = $provided['status'];
            if (isset($provided['data'])) {
                $response['data'] = base64_encode($provided['data']);
            }
        } else {
            $response['status'] = 404;
        }

        $this->writeFrame($response);
    }

    /**
     * Stops the worker.
     */
    public function close(): void
    {
        if (is_resource($this->proc)) {
            try {
                $this->writeFrame(['type' => 'shutdown']);
            } catch (Throwable $e) {
                // the process may be gone already
            }

            fclose($this->stdin);
            fclose($this->stdout);
            proc_close($this->proc);
            $this->proc = null;
        }
    }

    public function __destruct()
    {
        $this->close();
    }

    /**
     * Writes one length-prefixed JSON frame.
     */
    protected function writeFrame(array $message): void
    {
        $json = json_encode($message, JSON_UNESCAPED_SLASHES);
        if ($json === false) {
            throw new RuntimeException('cannot encode worker message');
        }

        fwrite($this->stdin, pack('N', strlen($json)) . $json);
    }

    /**
     * Reads one length-prefixed JSON frame.
     */
    protected function readFrame(): array
    {
        $header = $this->readBytes(4);
        $length = unpack('N', $header)[1];
        if ($length > (1 << 28)) {
            throw new RuntimeException("worker frame too large: {$length}");
        }

        $json = $this->readBytes($length);
        $message = json_decode($json, true);
        if (!is_array($message)) {
            throw new RuntimeException('bad worker frame: ' . $json);
        }

        return $message;
    }

    /**
     * Reads exactly $n bytes from the worker's stdout.
     */
    protected function readBytes(int $n): string
    {
        $data = '';
        while (strlen($data) < $n) {
            $chunk = fread($this->stdout, $n - strlen($data));
            if ($chunk === false || $chunk === '') {
                throw new RuntimeException('worker closed the connection');
            }

            $data .= $chunk;
        }

        return $data;
    }
}
