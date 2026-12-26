# Benchmark

Generated 2026-12-26 17:02 by `go run ./harness/cmd/bench -runs 21 -php-from harness/bench.md`. PHP 8.3.38 with OPcache (no JIT), stock dompdf 3.1.6. Warm median of 21 runs; cold is the first render in a fresh process. PHP columns from `harness/bench.md` (generated 2026-12-26 10:18); only Go was timed.

| Fixture                                                  | PHP warm   | PHP cold   | PHP peak | Go warm   | Go cold   | Go peak  | Speed-up |
| -------------------------------------------------------- | ---------- | ---------- | -------- | --------- | --------- | -------- | -------- |
| `fixtures/onpay/commission-invoice-affiliate.html`       | 41.3 ms    | 149.5 ms   | 10.4 MB  | 10.9 ms   | 61.1 ms   | 21.7 MB  | 3.8×     |
| `fixtures/onpay/commission-invoice-dropship.html`        | 41.3 ms    | 148.2 ms   | 10.4 MB  | 10.9 ms   | 63.0 ms   | 18.2 MB  | 3.8×     |
| `fixtures/onpay/commission-invoice-employee.html`        | 39.3 ms    | 146.2 ms   | 10.7 MB  | 10.7 ms   | 61.4 ms   | 22.0 MB  | 3.7×     |
| `fixtures/onpay/courier-dhlec.html`                      | 1032.2 ms  | 1129.5 ms  | 19.2 MB  | 176.1 ms  | 237.0 ms  | 37.3 MB  | 5.9×     |
| `fixtures/onpay/courier-jtexpress-a6.html`               | 83.9 ms    | 188.8 ms   | 11.4 MB  | 19.1 ms   | 69.7 ms   | 21.7 MB  | 4.4×     |
| `fixtures/onpay/courier-ninjavan-a4.html`                | 1068.9 ms  | 1187.5 ms  | 20.4 MB  | 93.8 ms   | 146.4 ms  | 30.0 MB  | 11.4×    |
| `fixtures/onpay/courier-ninjavan-thermal.html`           | 1066.6 ms  | 1166.7 ms  | 20.4 MB  | 91.6 ms   | 142.8 ms  | 30.0 MB  | 11.6×    |
| `fixtures/onpay/courier-posmy-a4.html`                   | 493.2 ms   | 599.9 ms   | 14.0 MB  | 29.3 ms   | 79.7 ms   | 22.2 MB  | 16.8×    |
| `fixtures/onpay/courier-posmy-thermal.html`              | 453.4 ms   | 559.3 ms   | 15.0 MB  | 18.4 ms   | 70.3 ms   | 22.2 MB  | 24.7×    |
| `fixtures/onpay/invoice-10pages.html`                    | 1747.9 ms  | 1791.8 ms  | 32.1 MB  | 380.1 ms  | 470.2 ms  | 95.0 MB  | 4.6×     |
| `fixtures/onpay/invoice-40pages.html`                    | 12816.5 ms | 11212.1 ms | 173.6 MB | 2765.9 ms | 2908.0 ms | 397.9 MB | 4.6×     |
| `fixtures/onpay/invoice-long.html`                       | 694.9 ms   | 797.2 ms   | 13.8 MB  | 143.2 ms  | 197.6 ms  | 46.0 MB  | 4.9×     |
| `fixtures/onpay/invoice-manager.html`                    | 146.1 ms   | 255.2 ms   | 10.9 MB  | 31.7 ms   | 81.2 ms   | 22.0 MB  | 4.6×     |
| `fixtures/onpay/invoice-noimg.html`                      | 57.9 ms    | 163.7 ms   | 10.0 MB  | 14.9 ms   | 67.5 ms   | 17.7 MB  | 3.9×     |
| `fixtures/onpay/invoice-rgba.html`                       | 390.1 ms   | 496.3 ms   | 14.2 MB  | 78.9 ms   | 139.1 ms  | 26.2 MB  | 4.9×     |
| `fixtures/onpay/invoice.html`                            | 343.5 ms   | 450.3 ms   | 13.3 MB  | 62.4 ms   | 112.2 ms  | 25.5 MB  | 5.5×     |
| `fixtures/onpay/ticket.html`                             | 86.4 ms    | 188.6 ms   | 11.4 MB  | 7.7 ms    | 57.5 ms   | 17.5 MB  | 11.2×    |
| `fixtures/mylink/invoice-plain.html`                     | 343.3 ms   | 577.4 ms   | 17.5 MB  | 91.8 ms   | 145.7 ms  | 30.1 MB  | 3.7×     |
| `fixtures/mylink/invoice.html`                           | 353.9 ms   | 576.8 ms   | 16.1 MB  | 93.7 ms   | 150.8 ms  | 34.0 MB  | 3.8×     |
| `fixtures/onsend/einvoice-addon.html`                    | 546.8 ms   | 780.4 ms   | 20.6 MB  | 91.4 ms   | 151.7 ms  | 34.2 MB  | 6.0×     |
| `fixtures/onsend/einvoice.html`                          | 590.8 ms   | 815.3 ms   | 21.2 MB  | 96.5 ms   | 158.8 ms  | 33.5 MB  | 6.1×     |
| `fixtures/onsend/invoice-addon.html`                     | 517.7 ms   | 755.8 ms   | 19.4 MB  | 84.7 ms   | 141.5 ms  | 30.0 MB  | 6.1×     |
| `fixtures/onsend/invoice-free.html`                      | 538.5 ms   | 767.5 ms   | 19.6 MB  | 91.6 ms   | 147.1 ms  | 30.2 MB  | 5.9×     |
| `fixtures/onsend/invoice-pending.html`                   | 509.9 ms   | 735.2 ms   | 19.3 MB  | 84.8 ms   | 142.0 ms  | 30.2 MB  | 6.0×     |
| `fixtures/onsend/invoice.html`                           | 534.1 ms   | 756.9 ms   | 18.9 MB  | 89.1 ms   | 149.7 ms  | 34.0 MB  | 6.0×     |
| `fixtures/oncert/certificate-appreciation-portrait.html` | 11085.6 ms | 11202.3 ms | 189.0 MB | 154.5 ms  | 225.6 ms  | 41.5 MB  | 71.7×    |
| `fixtures/oncert/certificate-appreciation.html`          | 10896.8 ms | 11146.4 ms | 186.7 MB | 105.0 ms  | 257.8 ms  | 57.7 MB  | 103.8×   |
| `fixtures/oncert/certificate-jpeg.html`                  | 1099.3 ms  | 1206.0 ms  | 146.3 MB | 55.2 ms   | 120.6 ms  | 25.7 MB  | 19.9×    |
| `fixtures/oncert/certificate-portrait.html`              | 10521.3 ms | 10679.5 ms | 187.8 MB | 139.2 ms  | 279.1 ms  | 57.7 MB  | 75.6×    |
| `fixtures/oncert/certificate.html`                       | 10790.3 ms | 11103.1 ms | 187.8 MB | 171.5 ms  | 315.4 ms  | 53.7 MB  | 62.9×    |
| `fixtures/oncert/invoice-pending.html`                   | 580.2 ms   | 829.1 ms   | 21.0 MB  | 99.4 ms   | 156.9 ms  | 30.5 MB  | 5.8×     |
| `fixtures/oncert/invoice.html`                           | 586.5 ms   | 808.5 ms   | 18.4 MB  | 100.5 ms  | 155.5 ms  | 34.2 MB  | 5.8×     |

Geometric mean speed-up: **8.6×** over 32 fixtures; slowest fixture 3.7×. Goal: at least 5× on every fixture and on the mean.
