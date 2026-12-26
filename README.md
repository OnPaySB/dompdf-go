# dompdf-go

[![Latest Version on Packagist](https://img.shields.io/packagist/v/onpay/dompdf-go.svg?style=flat-square)](https://packagist.org/packages/onpay/dompdf-go)
[![Total Downloads](https://img.shields.io/packagist/dt/onpay/dompdf-go.svg?style=flat-square)](https://packagist.org/packages/onpay/dompdf-go)
[![License](https://img.shields.io/packagist/l/onpay/dompdf-go?style=flat-square)](https://packagist.org/packages/onpay/dompdf-go)

HTML and CSS to PDF for PHP, Laravel and Go: a Go port of [dompdf](https://github.com/dompdf/dompdf) 3.1.6 that renders the same documents faster.

- **Same output:** text, positions, graphics, images and fonts are compared with dompdf's own output on a corpus of test documents.
- **Same API:** the PHP package has the API of `dompdf/dompdf`, and its Laravel layer that of `barryvdh/laravel-dompdf`.
- **One binary:** Composer installs it. There is no browser, PHP extension or system library to set up.

> **Status:** v0.1.x are test releases. Compare the PDFs of your own templates with dompdf's before you switch.

## Installation

The package needs PHP 8.3 or newer with `proc_open` enabled. The binary runs on Linux and macOS (x64 and arm64) and Windows (x64).

```sh
composer config allow-plugins.onpay/dompdf-go true
composer require onpay/dompdf-go
```

The package contains a Composer plugin, which Composer runs only when it is allowed. After every `composer install` and `composer update`, it downloads the binary for the current platform from the GitHub release and checks it against the SHA-256 the package lists.

| To                                                                          | Do this                                                |
| --------------------------------------------------------------------------- | ------------------------------------------------------ |
| Install the binary by hand                                                  | `vendor/bin/dompdf-go-install`                         |
| Install another platform's binary, such as for a VM that shares the project | `vendor/bin/dompdf-go-install linux-amd64`             |
| Make Composer fail when the binary can't be installed, instead of warning   | `DOMPDF_GO_INSTALL_STRICT=1`                           |
| Download from a mirror or a local directory                                 | `DOMPDF_GO_DOWNLOAD_URL=https://example.com/dompdf-go` |
| Use your own build                                                          | `DOMPDF_GO_BIN=/path/to/dompdf-go`                     |

The platforms are `linux-amd64`, `linux-arm64`, `darwin-amd64`, `darwin-arm64` and `windows-amd64`.

## Laravel

Laravel 13 discovers the package on its own.

```php
use Onpay\DompdfGo\Laravel\Facades\Pdf;

return Pdf::loadView('invoices.show', ['invoice' => $invoice])
    ->setPaper('a4')
    ->stream('invoice.pdf');
```

`download()`, `save()` and `output()` work as they do in `barryvdh/laravel-dompdf`. By default, fonts and their metrics are kept in `storage/fonts`, which must exist and be writable. To change the settings, publish the configuration:

```sh
php artisan vendor:publish --tag=dompdf-go
```

### Moving from barryvdh/laravel-dompdf

1. Remove `barryvdh/laravel-dompdf`: both packages register the `Pdf` alias and the same container bindings.
2. Replace `Barryvdh\DomPDF\Facade\Pdf` with `Onpay\DompdfGo\Laravel\Facades\Pdf`.
3. Copy your settings from `config/dompdf.php` to `config/dompdf-go.php`. The keys have the same names.
4. Replace classes used directly, such as `Dompdf\Dompdf` and `Dompdf\Options`, with those in `Onpay\DompdfGo`.

### Worker

By default the package starts the binary once and keeps it running while the PHP process holds it, so a queue worker renders every document after the first one warm. Under PHP-FPM that is one request. Set `DOMPDF_GO_WORKER=false` to start the binary for each document instead.

## PHP

```php
use Onpay\DompdfGo\Dompdf;

$dompdf = new Dompdf(['defaultFont' => 'DejaVu Sans']);
$dompdf->loadHtml('<h1>Invoice</h1>');
$dompdf->setPaper('A4');
$dompdf->render();

file_put_contents('invoice.pdf', $dompdf->output());
```

This starts the binary for each document. To render several with one process, pass a worker:

```php
use Onpay\DompdfGo\WorkerTransport;

$worker = new WorkerTransport();
$dompdf = new Dompdf([], $worker);
```

## Command line

```sh
dompdf-go render --paper=A4 --default-font="DejaVu Sans" invoice.html invoice.pdf
cat invoice.html | dompdf-go render - - > invoice.pdf
```

Every dompdf option is a flag, such as `--dpi=96` or `--enable-remote=true`. The binary reads dompdf's stylesheet and fonts at runtime. It finds them by itself when Composer installed it; elsewhere, pass the directory that holds `lib` with `--root` or `DOMPDF_GO_ROOT`, which is `php/dompdf-go` in this repository.

## Go

```sh
go get github.com/onpaysb/dompdf-go
```

```go
options := dompdf.NewOptions("/path/to/php/dompdf-go") // the directory that holds lib
doc := dompdf.New(options)
doc.LoadHTML([]byte("<h1>Invoice</h1>"), "")
doc.SetPaper("A4", "portrait")
doc.Render()

err := os.WriteFile("invoice.pdf", doc.Output(true), 0o644)
```

The package is `github.com/onpaysb/dompdf-go/dompdf`.

## Differences from dompdf

- **No inline PHP:** `<script type="text/php">` isn't run, and turning on `isPhpEnabled` is an error. To add page numbers, use CSS counters or `getCanvas()->page_text()`.
- **CPDF only:** the PDFLib and GD backends aren't included.
- **Not byte for byte the same:** object numbers, IDs, dates and compressed bytes can differ. The PDF's producer is `dompdf-go`.
- **Images aren't re-encoded when they needn't be:** opaque PNGs, and backgrounds shown whole, go into the PDF as they are. dompdf resamples such backgrounds, so they can look slightly different.
- **SVG images look different:** they are drawn with [svgreader](https://github.com/boxesandglue/svgreader). Gradients, group opacity and nested viewports work, which dompdf doesn't draw correctly. Clipping, masks, filters, patterns, gradient strokes and images inside an SVG aren't drawn, and a `<tspan>` can't have a position of its own. An SVG that is too large or complex is shown as a broken image.
- **Very long `url()` values:** dompdf drops an inline `style` background over about 500 KB. dompdf-go draws it.

[PLAN.md](PLAN.md#out-of-scope) has the full list.

## Speed

Compared with dompdf 3.1.6 on PHP 8.3 with OPcache, on the same Windows machine:

| Document                          | dompdf   | dompdf-go | Faster |
| --------------------------------- | -------- | --------- | ------ |
| Invoice without images            | 58 ms    | 10 ms     | 6.0×   |
| Invoice with a logo               | 344 ms   | 20 ms     | 17.0×  |
| Ticket with a QR code             | 86 ms    | 6 ms      | 13.7×  |
| Ten-page invoice                  | 1,748 ms | 215 ms    | 8.1×   |
| Courier label                     | 1,069 ms | 13 ms     | 80.1×  |
| Certificate with a full-page JPEG | 1,099 ms | 55 ms     | 19.8×  |

These are medians of 21 renders in a process that is already running and has converted the images before. The first document takes longer, such as 144 ms for the courier label. Over all 32 documents the geometric mean is 17.5×, and the slowest is 5.1×. [harness/bench.md](harness/bench.md) has every result, with first renders and memory.

## Development

- [PLAN.md](PLAN.md): goals, approach and the milestone checklist
- [AGENTS.md](AGENTS.md): how to build and check it
- [CHANGELOG.md](CHANGELOG.md): what changed in each release

## Licence

LGPL-2.1, as dompdf. [THIRD-PARTY-NOTICES](THIRD-PARTY-NOTICES) lists the other software and fonts included.
