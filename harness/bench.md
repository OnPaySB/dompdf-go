# Benchmark

Generated 2026-12-26 14:30 by `go run ./harness/cmd/bench -runs 21 -php-from harness/bench.md`. PHP 8.3.38 with OPcache (no JIT), stock dompdf 3.1.6. Warm median of 21 runs; cold is the first render in a fresh process. PHP columns from `harness/bench.md` (generated 2026-12-26 10:18); only Go was timed.

| Fixture                                                  | PHP warm   | PHP cold   | PHP peak | Go warm   | Go cold   | Go peak  | Speed-up |
| -------------------------------------------------------- | ---------- | ---------- | -------- | --------- | --------- | -------- | -------- |
| `fixtures/onpay/commission-invoice-affiliate.html`       | 41.3 ms    | 149.5 ms   | 10.4 MB  | 14.3 ms   | 61.0 ms   | 22.0 MB  | 2.9×     |
| `fixtures/onpay/commission-invoice-dropship.html`        | 41.3 ms    | 148.2 ms   | 10.4 MB  | 14.6 ms   | 61.7 ms   | 21.7 MB  | 2.8×     |
| `fixtures/onpay/commission-invoice-employee.html`        | 39.3 ms    | 146.2 ms   | 10.7 MB  | 13.6 ms   | 63.4 ms   | 17.2 MB  | 2.9×     |
| `fixtures/onpay/courier-dhlec.html`                      | 1032.2 ms  | 1129.5 ms  | 19.2 MB  | 177.1 ms  | 234.0 ms  | 37.2 MB  | 5.8×     |
| `fixtures/onpay/courier-jtexpress-a6.html`               | 83.9 ms    | 188.8 ms   | 11.4 MB  | 21.3 ms   | 69.7 ms   | 22.0 MB  | 3.9×     |
| `fixtures/onpay/courier-ninjavan-a4.html`                | 1068.9 ms  | 1187.5 ms  | 20.4 MB  | 101.5 ms  | 145.3 ms  | 30.0 MB  | 10.5×    |
| `fixtures/onpay/courier-ninjavan-thermal.html`           | 1066.6 ms  | 1166.7 ms  | 20.4 MB  | 94.4 ms   | 144.2 ms  | 29.5 MB  | 11.3×    |
| `fixtures/onpay/courier-posmy-a4.html`                   | 493.2 ms   | 599.9 ms   | 14.0 MB  | 32.4 ms   | 81.5 ms   | 25.7 MB  | 15.2×    |
| `fixtures/onpay/courier-posmy-thermal.html`              | 453.4 ms   | 559.3 ms   | 15.0 MB  | 21.6 ms   | 70.9 ms   | 22.0 MB  | 21.0×    |
| `fixtures/onpay/invoice-10pages.html`                    | 1747.9 ms  | 1791.8 ms  | 32.1 MB  | 377.0 ms  | 453.7 ms  | 99.3 MB  | 4.6×     |
| `fixtures/onpay/invoice-40pages.html`                    | 12816.5 ms | 11212.1 ms | 173.6 MB | 2711.3 ms | 2913.8 ms | 385.9 MB | 4.7×     |
| `fixtures/onpay/invoice-long.html`                       | 694.9 ms   | 797.2 ms   | 13.8 MB  | 144.2 ms  | 200.2 ms  | 42.5 MB  | 4.8×     |
| `fixtures/onpay/invoice-manager.html`                    | 146.1 ms   | 255.2 ms   | 10.9 MB  | 34.1 ms   | 83.1 ms   | 26.2 MB  | 4.3×     |
| `fixtures/onpay/invoice-noimg.html`                      | 57.9 ms    | 163.7 ms   | 10.0 MB  | 17.6 ms   | 64.1 ms   | 22.0 MB  | 3.3×     |
| `fixtures/onpay/invoice-rgba.html`                       | 390.1 ms   | 496.3 ms   | 14.2 MB  | 81.3 ms   | 128.9 ms  | 26.2 MB  | 4.8×     |
| `fixtures/onpay/invoice.html`                            | 343.5 ms   | 450.3 ms   | 13.3 MB  | 65.6 ms   | 119.3 ms  | 26.0 MB  | 5.2×     |
| `fixtures/onpay/ticket.html`                             | 86.4 ms    | 188.6 ms   | 11.4 MB  | 10.9 ms   | 58.3 ms   | 17.7 MB  | 7.9×     |
| `fixtures/mylink/invoice-plain.html`                     | 343.3 ms   | 577.4 ms   | 17.5 MB  | 94.1 ms   | 149.5 ms  | 26.0 MB  | 3.6×     |
| `fixtures/mylink/invoice.html`                           | 353.9 ms   | 576.8 ms   | 16.1 MB  | 96.0 ms   | 147.4 ms  | 30.1 MB  | 3.7×     |
| `fixtures/onsend/einvoice-addon.html`                    | 546.8 ms   | 780.4 ms   | 20.6 MB  | 93.6 ms   | 151.6 ms  | 34.2 MB  | 5.8×     |
| `fixtures/onsend/einvoice.html`                          | 590.8 ms   | 815.3 ms   | 21.2 MB  | 98.4 ms   | 153.2 ms  | 34.2 MB  | 6.0×     |
| `fixtures/onsend/invoice-addon.html`                     | 517.7 ms   | 755.8 ms   | 19.4 MB  | 87.4 ms   | 147.5 ms  | 30.2 MB  | 5.9×     |
| `fixtures/onsend/invoice-free.html`                      | 538.5 ms   | 767.5 ms   | 19.6 MB  | 92.7 ms   | 185.8 ms  | 30.0 MB  | 5.8×     |
| `fixtures/onsend/invoice-pending.html`                   | 509.9 ms   | 735.2 ms   | 19.3 MB  | 86.8 ms   | 143.5 ms  | 30.2 MB  | 5.9×     |
| `fixtures/onsend/invoice.html`                           | 534.1 ms   | 756.9 ms   | 18.9 MB  | 91.8 ms   | 145.7 ms  | 29.7 MB  | 5.8×     |
| `fixtures/oncert/certificate-appreciation-portrait.html` | 11085.6 ms | 11202.3 ms | 189.0 MB | 155.8 ms  | 224.6 ms  | 42.0 MB  | 71.2×    |
| `fixtures/oncert/certificate-appreciation.html`          | 10896.8 ms | 11146.4 ms | 186.7 MB | 108.4 ms  | 263.6 ms  | 54.2 MB  | 100.5×   |
| `fixtures/oncert/certificate-jpeg.html`                  | 1099.3 ms  | 1206.0 ms  | 146.3 MB | 57.6 ms   | 109.8 ms  | 26.0 MB  | 19.1×    |
| `fixtures/oncert/certificate-portrait.html`              | 10521.3 ms | 10679.5 ms | 187.8 MB | 141.4 ms  | 287.1 ms  | 57.7 MB  | 74.4×    |
| `fixtures/oncert/certificate.html`                       | 10790.3 ms | 11103.1 ms | 187.8 MB | 173.7 ms  | 317.6 ms  | 49.5 MB  | 62.1×    |
| `fixtures/oncert/invoice-pending.html`                   | 580.2 ms   | 829.1 ms   | 21.0 MB  | 101.7 ms  | 157.7 ms  | 34.2 MB  | 5.7×     |
| `fixtures/oncert/invoice.html`                           | 586.5 ms   | 808.5 ms   | 18.4 MB  | 105.4 ms  | 158.5 ms  | 30.0 MB  | 5.6×     |

Geometric mean speed-up: **8.0×** over 32 fixtures; slowest fixture 2.8×. Goal: at least 5× on every fixture and on the mean.
