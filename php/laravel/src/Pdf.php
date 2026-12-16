<?php

namespace Onpay\DompdfGo\Laravel;

use Exception;
use Illuminate\Contracts\Config\Repository as ConfigRepository;
use Illuminate\Contracts\View\Factory as ViewFactory;
use Illuminate\Filesystem\Filesystem;
use Illuminate\Http\Response;
use Illuminate\Support\Facades\Storage;
use Illuminate\Support\Str;
use Onpay\DompdfGo\Canvas;
use Onpay\DompdfGo\Dompdf;
use Onpay\DompdfGo\FontMetrics;
use Onpay\DompdfGo\Options;
use Symfony\Component\HttpFoundation\HeaderUtils;
use UnexpectedValueException;

/**
 * The Laravel wrapper, with the API of barryvdh/laravel-dompdf's
 * Barryvdh\DomPDF\PDF: `Pdf::loadView(...)->setPaper(...)->download()` works
 * unchanged. Calls it doesn't define go to the Dompdf instance, as in
 * laravel-dompdf.
 *
 * @method Pdf setBaseHost(string $baseHost)
 * @method Pdf setBasePath(string $basePath)
 * @method Pdf setPaper(string|float[] $paper, string $orientation = 'portrait')
 * @method Pdf setProtocol(string $protocol)
 * @method string getBaseHost()
 * @method string getBasePath()
 * @method Canvas getCanvas()
 * @method FontMetrics getFontMetrics()
 * @method Options getOptions()
 * @method string getPaperOrientation()
 * @method float[] getPaperSize()
 * @method string getProtocol()
 * @method array getWarnings()
 */
class Pdf
{
    protected bool $rendered = false;
    protected bool $showWarnings;

    public function __construct(
        protected Dompdf $dompdf,
        protected ConfigRepository $config,
        protected Filesystem $files,
        protected ViewFactory $view,
    ) {
        $this->showWarnings = (bool) $this->config->get('dompdf-go.show_warnings', false);
    }

    /**
     * Returns the Dompdf instance.
     */
    public function getDomPDF(): Dompdf
    {
        return $this->dompdf;
    }

    /**
     * Shows or hides warnings: when shown, render() throws on them.
     */
    public function setWarnings(bool $warnings): self
    {
        $this->showWarnings = $warnings;

        return $this;
    }

    /**
     * Loads an HTML string.
     */
    public function loadHTML(string $string, string|null $encoding = null): self
    {
        $this->dompdf->loadHtml($this->convertEntities($string), $encoding);
        $this->rendered = false;

        return $this;
    }

    /**
     * Loads an HTML file.
     */
    public function loadFile(string $file): self
    {
        $this->dompdf->loadHtmlFile($file);
        $this->rendered = false;

        return $this;
    }

    /**
     * Adds document information entries.
     *
     * @param  array<string, string>  $info
     */
    public function addInfo(array $info): self
    {
        foreach ($info as $name => $value) {
            $this->dompdf->addInfo($name, $value);
        }

        return $this;
    }

    /**
     * Renders a view to HTML and loads it.
     */
    public function loadView(string $view, array $data = [], array $mergeData = [], string|null $encoding = null): self
    {
        $html = $this->view->make($view, $data, $mergeData)->render();

        return $this->loadHTML($html, $encoding);
    }

    /**
     * Sets one option, or several from an array.
     */
    public function setOption(array|string $attribute, mixed $value = null): self
    {
        $this->dompdf->getOptions()->set($attribute, $value);

        return $this;
    }

    /**
     * Replaces all the options, optionally on top of the configured ones.
     */
    public function setOptions(array $options, bool $mergeWithDefaults = false): self
    {
        if ($mergeWithDefaults) {
            $options = array_merge(app()->make('dompdf.options'), $options);
        }

        $this->dompdf->setOptions(new Options($options));

        return $this;
    }

    /**
     * Returns the PDF. The "compress" option (default 1) turns stream
     * compression on or off.
     */
    public function output(array $options = []): string
    {
        if (!$this->rendered) {
            $this->render();
        }

        return $this->dompdf->output($options);
    }

    /**
     * Saves the PDF to a file, on a disk when one is given or configured.
     */
    public function save(string $filename, string|null $disk = null): self
    {
        $disk = $disk ?: $this->config->get('dompdf-go.disk');

        if (!is_null($disk)) {
            Storage::disk($disk)->put($filename, $this->output());

            return $this;
        }

        $this->files->put($filename, $this->output());

        return $this;
    }

    /**
     * Returns a response that downloads the PDF.
     */
    public function download(string $filename = 'document.pdf'): Response
    {
        $output = $this->output();

        return new Response($output, 200, [
            'Content-Type' => 'application/pdf',
            'Content-Disposition' => HeaderUtils::makeDisposition('attachment', $filename, $this->fallbackName($filename)),
            'Content-Length' => strlen($output),
        ]);
    }

    /**
     * Returns a response that shows the PDF in the browser.
     */
    public function stream(string $filename = 'document.pdf'): Response
    {
        $output = $this->output();

        return new Response($output, 200, [
            'Content-Type' => 'application/pdf',
            'Content-Disposition' => HeaderUtils::makeDisposition('inline', $filename, $this->fallbackName($filename)),
        ]);
    }

    /**
     * Renders the PDF, throwing on warnings when they are shown.
     */
    public function render(): void
    {
        $this->dompdf->render();

        if ($this->showWarnings) {
            $warnings = $this->dompdf->getWarnings();
            if ($warnings !== []) {
                throw new Exception(implode("\n", $warnings) . "\n");
            }
        }

        $this->rendered = true;
    }

    /**
     * Encrypts the PDF with a user and an owner password. The permissions
     * are "print", "modify", "copy" and "add".
     *
     * @param  array<string>  $pc
     */
    public function setEncryption(string $password, string $ownerpassword = '', array $pc = []): void
    {
        $this->dompdf->getCanvas()->get_cpdf()->setEncryption($password, $ownerpassword, $pc);
        $this->rendered = false;
    }

    /**
     * Handles calls into the Dompdf instance.
     */
    public function __call(string $method, array $parameters): mixed
    {
        if (method_exists($this->dompdf, $method)) {
            $return = $this->dompdf->{$method}(...$parameters);

            return $return === $this->dompdf ? $this : $return;
        }

        throw new UnexpectedValueException("Method [{$method}] does not exist on PDF instance.");
    }

    /**
     * Replaces the euro and pound signs with entities, unless turned off
     * with dompdf-go.convert_entities.
     */
    protected function convertEntities(string $subject): string
    {
        if ($this->config->get('dompdf-go.convert_entities', true) === false) {
            return $subject;
        }

        return str_replace(['€', '£'], ['&euro;', '&pound;'], $subject);
    }

    /**
     * Makes a safe fallback file name.
     */
    protected function fallbackName(string $filename): string
    {
        return str_replace('%', '', Str::ascii($filename));
    }
}
