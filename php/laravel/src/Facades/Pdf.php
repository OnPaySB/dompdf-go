<?php

namespace Onpay\DompdfGo\Laravel\Facades;

use Illuminate\Http\Response;
use Illuminate\Support\Facades\Facade;
use Onpay\DompdfGo\Dompdf;
use Onpay\DompdfGo\Laravel\Pdf as PdfWrapper;
use RuntimeException;

/**
 * The Pdf facade, as barryvdh/laravel-dompdf's: every call starts on a new
 * wrapper, so one document's paper and options never leak into the next.
 *
 * @method static Dompdf getDomPDF()
 * @method static PdfWrapper setWarnings(bool $warnings)
 * @method static PdfWrapper loadView(string $view, array $data = [], array $mergeData = [], string|null $encoding = null)
 * @method static PdfWrapper loadHTML(string $string, string|null $encoding = null)
 * @method static PdfWrapper loadFile(string $file)
 * @method static PdfWrapper addInfo(array $info)
 * @method static PdfWrapper setOption(array|string $attribute, mixed $value = null)
 * @method static PdfWrapper setOptions(array $options, bool $mergeWithDefaults = false)
 * @method static PdfWrapper setPaper(string|array $paper, string $orientation = 'portrait')
 * @method static PdfWrapper setBasePath(string $basePath)
 * @method static string output(array $options = [])
 * @method static PdfWrapper save(string $filename, string|null $disk = null)
 * @method static Response download(string $filename = 'document.pdf')
 * @method static Response stream(string $filename = 'document.pdf')
 *
 * @see PdfWrapper
 */
class Pdf extends Facade
{
    protected static function getFacadeAccessor(): string
    {
        return 'dompdf.wrapper';
    }

    /**
     * Resolves a new wrapper for every call.
     */
    public static function __callStatic($method, $args)
    {
        $app = static::getFacadeApplication();
        if (!$app) {
            throw new RuntimeException('A facade root has not been set.');
        }

        return $app->make(static::getFacadeAccessor())->{$method}(...$args);
    }
}
