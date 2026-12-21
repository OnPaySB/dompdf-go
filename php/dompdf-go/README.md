# php/dompdf-go

The PHP code of the Composer package `onpay/dompdf-go` (namespace `Onpay\DompdfGo\`): the dompdf API, the transports that run the binary (one process per document, or a warm worker), the installer and the Composer plugin that downloads the binary. The package's `composer.json` is at the root of the repository; the Laravel layer is in [`php/laravel`](../laravel).

- `bin/`: `dompdf-go-install`, and the installed binary
- `lib/`: the stylesheet and fonts of dompdf the binary reads at runtime
- `tests/`: the corpus test, run from the repository root with `composer test`
