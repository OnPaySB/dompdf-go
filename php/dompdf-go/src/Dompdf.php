<?php

namespace Onpay\DompdfGo;

use LogicException;
use RuntimeException;

/**
 * The dompdf API (Dompdf\Dompdf) on top of the dompdf-go binary, so code
 * written for dompdf runs unchanged:
 *
 *     $dompdf = new Dompdf(['defaultPaperSize' => 'a4']);
 *     $dompdf->loadHtml($html);
 *     $dompdf->render();
 *     $dompdf->getCanvas()->page_text(520, 810, '{PAGE_NUM}', $font, 8);
 *     $dompdf->stream('invoice.pdf');
 *
 * The binary runs at the first output(), stream() or warnings access after
 * render(), so canvas calls made after render() cost no second render. A
 * change after that renders again on the next output.
 */
class Dompdf
{
    /**
     * The transport to the binary.
     */
    protected Transport $transport;

    protected Options $options;
    protected Canvas $canvas;
    protected FontMetrics $fontMetrics;
    protected string|null $html = null;
    protected string|null $encoding = null;
    protected string|array|null $paperSize = null;
    protected string $paperOrientation = 'portrait';
    protected string $protocol = '';
    protected string $baseHost = '';
    protected string $basePath = '';

    /**
     * The addInfo entries as [label, value] pairs, in call order.
     */
    protected array $info = [];

    /**
     * Whether render() was called since the document changed.
     */
    protected bool $renderRequested = false;

    /**
     * The result of the last render: ['pdf' => ..., 'warnings' => ...], with
     * the compress flag it was rendered with.
     */
    protected array|null $result = null;

    protected bool $resultCompress = true;

    public function __construct(array|Options|null $options = null, Transport|null $transport = null)
    {
        $this->options = $options instanceof Options ? $options : new Options($options);
        $this->transport = $transport ?? new ProcessTransport();
        $this->canvas = new Canvas($this);
        $this->fontMetrics = new FontMetrics();
    }

    /**
     * Sets the transport (the CLI or worker driver).
     */
    public function setTransport(Transport $transport): self
    {
        $this->transport = $transport;

        return $this;
    }

    public function getTransport(): Transport
    {
        return $this->transport;
    }

    /**
     * Loads an HTML string (Dompdf::loadHtml).
     */
    public function loadHtml(string $str, string|null $encoding = null): void
    {
        $this->html = $str;
        $this->encoding = $encoding;
        $this->invalidate();
    }

    /**
     * Loads an HTML file (Dompdf::loadHtmlFile). Relative URLs resolve from
     * the file's directory unless a base path, host or protocol is set.
     */
    public function loadHtmlFile(string $file, string|null $encoding = null): void
    {
        $contents = @file_get_contents($file);
        if ($contents === false) {
            throw new RuntimeException("File '{$file}' not found.");
        }

        if ($this->protocol === '' && $this->baseHost === '' && $this->basePath === '') {
            $path = realpath($file);
            if ($path !== false) {
                $this->protocol = 'file://';
                $this->basePath = dirname($path) . DIRECTORY_SEPARATOR;
            }
        }

        $this->loadHtml($contents, $encoding);
    }

    /**
     * Sets the paper size and orientation (Dompdf::setPaper).
     *
     * @param  string|float[]  $size  a paper name ("A4") or an [x1, y1, x2, y2] box
     */
    public function setPaper(string|array $size, string $orientation = 'portrait'): self
    {
        $this->paperSize = $size;
        $this->paperOrientation = $orientation;
        $this->invalidate();

        return $this;
    }

    /**
     * Returns the paper box in points (Dompdf::getPaperSize).
     */
    public function getPaperSize(): array
    {
        return Paper::size($this->paperSize ?? (string) $this->options->get('defaultPaperSize'), $this->getPaperOrientation());
    }

    /**
     * Returns the paper orientation (Dompdf::getPaperOrientation).
     */
    public function getPaperOrientation(): string
    {
        return $this->paperSize === null ? (string) $this->options->get('defaultPaperOrientation') : $this->paperOrientation;
    }

    /**
     * Replaces the options (Dompdf::setOptions).
     */
    public function setOptions(array|Options $options): self
    {
        $this->options = $options instanceof Options ? $options : new Options($options);
        $this->invalidate();

        return $this;
    }

    /**
     * Returns the options (Dompdf::getOptions). Changes made through them
     * apply to the next render.
     */
    public function getOptions(): Options
    {
        $this->invalidate();

        return $this->options;
    }

    public function setProtocol(string $protocol): self
    {
        $this->protocol = $protocol;
        $this->invalidate();

        return $this;
    }

    public function getProtocol(): string
    {
        return $this->protocol;
    }

    public function setBaseHost(string $baseHost): self
    {
        $this->baseHost = $baseHost;
        $this->invalidate();

        return $this;
    }

    public function getBaseHost(): string
    {
        return $this->baseHost;
    }

    public function setBasePath(string $basePath): self
    {
        $this->basePath = $basePath;
        $this->invalidate();

        return $this;
    }

    public function getBasePath(): string
    {
        return $this->basePath;
    }

    /**
     * Adds a document information entry (Dompdf::addInfo): Title, Author,
     * Subject, Keywords, Creator, Producer and so on. The document's <title>
     * and <meta> tags win, as in dompdf.
     */
    public function addInfo(string $label, string $value): void
    {
        $this->info[] = [$label, $value];
        $this->invalidate();
    }

    /**
     * Alias of addInfo (Dompdf::add_info).
     */
    public function add_info(string $label, string $value): void
    {
        $this->addInfo($label, $value);
    }

    /**
     * Returns the canvas, for page text and lines and encryption
     * (Dompdf::getCanvas).
     */
    public function getCanvas(): Canvas
    {
        return $this->canvas;
    }

    /**
     * Returns the font lookups for canvas text (Dompdf::getFontMetrics).
     */
    public function getFontMetrics(): FontMetrics
    {
        return $this->fontMetrics;
    }

    /**
     * Renders the document (Dompdf::render). The binary runs at the next
     * output, so canvas calls after this still go into the same render.
     */
    public function render(): void
    {
        if ($this->html === null) {
            throw new LogicException('No document loaded: call loadHtml or loadHtmlFile first.');
        }

        $this->renderRequested = true;
    }

    /**
     * Returns the PDF (Dompdf::output). The "compress" option (default
     * true) turns stream compression on or off.
     */
    public function output(array $options = []): string
    {
        return $this->result((bool) ($options['compress'] ?? true))['pdf'];
    }

    /**
     * Sends the PDF to the browser (Dompdf::stream). The "Attachment" option
     * (default true) chooses a download over inline display, and "compress"
     * (default true) stream compression.
     */
    public function stream(string $filename = 'document.pdf', array $options = []): void
    {
        if (headers_sent()) {
            exit('Unable to stream pdf: headers already sent');
        }

        $pdf = ltrim($this->output(['compress' => $options['compress'] ?? true]));
        $filename = str_replace(["\n", "'"], '', basename($filename, '.pdf')) . '.pdf';
        $attachment = ($options['Attachment'] ?? true) ? 'attachment' : 'inline';

        header('Content-Type: application/pdf');
        header('Content-Length: ' . strlen($pdf));
        header('Content-Disposition: ' . contentDisposition($attachment, $filename));
        echo $pdf;
        flush();
    }

    /**
     * Returns the warnings of the render (dompdf's $_dompdf_warnings).
     */
    public function getWarnings(): array
    {
        return $this->renderRequested ? $this->result($this->resultCompress)['warnings'] : [];
    }

    /**
     * Drops the last render after a change to the document.
     *
     * @internal
     */
    public function invalidate(): void
    {
        $this->result = null;
    }

    /**
     * Renders through the binary when there is no render with this compress
     * flag yet, and returns it.
     */
    protected function result(bool $compress): array
    {
        if (!$this->renderRequested) {
            $this->render();
        }

        if ($this->result !== null && $this->resultCompress === $compress) {
            return $this->result;
        }

        $request = [
            'html' => $this->html,
            'options' => $this->options->toArray(),
            'base_path' => $this->basePath,
            'protocol' => $this->protocol,
            'base_host' => $this->baseHost,
            'info' => $this->info,
            'compress' => $compress,
        ] + $this->canvas->toRequest();
        if ($this->encoding !== null) {
            $request['encoding'] = $this->encoding;
        }

        if ($this->paperSize !== null) {
            $request['paper'] = [$this->paperSize, $this->paperOrientation];
        }

        $result = $this->transport->render($request);
        $result['warnings'] ??= [];

        global $_dompdf_warnings;
        $_dompdf_warnings = $result['warnings'];

        $this->result = $result;
        $this->resultCompress = $compress;

        return $result;
    }
}
