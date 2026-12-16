<?php

namespace Onpay\DompdfGo;

/**
 * A render transport: drives the Go binary in one-shot (ProcessTransport) or
 * as a warm worker (WorkerTransport).
 */
interface Transport
{
    /**
     * Renders one document. The request keys are:
     *
     *  - html: the HTML document
     *  - encoding: the loadHtml encoding
     *  - options: dompdf option names (the set() key mapping)
     *  - base_path, protocol, base_host: the base for relative URLs
     *  - paper: [size, orientation] as Dompdf::setPaper
     *  - info: [[label, value], ...] as Dompdf::addInfo
     *  - canvas: page_text/page_line operations after rendering
     *  - encryption: {password, owner_password, permissions} as Cpdf::setEncryption
     *  - compress: false to turn off stream compression
     *  - resources: "callback" to serve resources over the transport (worker only)
     *
     * Returns ['pdf' => string, 'warnings' => string[]]; the worker adds
     * 'ms', the render time.
     *
     * @param  array  $request
     * @return array
     */
    public function render(array $request): array;
}
