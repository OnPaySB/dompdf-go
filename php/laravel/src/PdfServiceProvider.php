<?php

namespace Onpay\DompdfGo\Laravel;

use Illuminate\Support\ServiceProvider;
use Onpay\DompdfGo\Dompdf;
use Onpay\DompdfGo\ProcessTransport;
use Onpay\DompdfGo\WorkerTransport;
use RuntimeException;

/**
 * The Laravel service provider, with the bindings of barryvdh/laravel-dompdf
 * ("dompdf.options", "dompdf" and "dompdf.wrapper") and the settings of its
 * config/dompdf.php in config/dompdf-go.php, so it swaps in place. The
 * transport to the binary is shared by the process: a warm worker when
 * dompdf-go.binary.worker is on, one-shot CLI renders otherwise.
 * Each Dompdf and wrapper is new, so paper, options and canvas calls never
 * carry over from one document to the next.
 */
class PdfServiceProvider extends ServiceProvider
{
    public function register(): void
    {
        $this->mergeConfigFrom(__DIR__ . '/../config/dompdf-go.php', 'dompdf-go');

        $this->app->singleton('dompdf-go.transport', function ($app) {
            $config = $app['config']->get('dompdf-go.binary', []);
            $binary = $config['path'] ?? null;
            $flags = $config['flags'] ?? [];

            return empty($config['worker'])
                ? new ProcessTransport($binary, $flags)
                : new WorkerTransport($binary, $flags);
        });

        $this->app->bind('dompdf.options', function ($app) {
            return $app['config']->get('dompdf-go.options', []);
        });

        $this->app->bind('dompdf', function ($app) {
            $dompdf = new Dompdf($app->make('dompdf.options'), $app['dompdf-go.transport']);
            $path = realpath($app['config']->get('dompdf-go.public_path') ?: base_path('public'));
            if ($path === false) {
                throw new RuntimeException('Cannot resolve public path');
            }

            $dompdf->setBasePath($path);

            return $dompdf;
        });
        $this->app->alias('dompdf', Dompdf::class);

        $this->app->bind('dompdf.wrapper', function ($app) {
            return new Pdf($app['dompdf'], $app['config'], $app['files'], $app['view']);
        });
        $this->app->alias('dompdf.wrapper', Pdf::class);
    }

    public function boot(): void
    {
        if ($this->app->runningInConsole()) {
            $this->publishes([
                __DIR__ . '/../config/dompdf-go.php' => config_path('dompdf-go.php'),
            ], 'dompdf-go');
        }
    }
}
