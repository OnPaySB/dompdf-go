# Benchmark

Generated 2026-12-26 15:35 by `go run ./harness/cmd/bench -runs 21 -php-from harness/bench.md`. PHP 8.3.38 with OPcache (no JIT), stock dompdf 3.1.6. Warm median of 21 runs; cold is the first render in a fresh process. PHP columns from `harness/bench.md` (generated 2026-12-26 10:18); only Go was timed.

| Fixture                                                  | PHP warm   | PHP cold   | PHP peak | Go warm   | Go cold   | Go peak  | Speed-up |
| -------------------------------------------------------- | ---------- | ---------- | -------- | --------- | --------- | -------- | -------- |
| `fixtures/onpay/commission-invoice-affiliate.html`       | 41.3 ms    | 149.5 ms   | 10.4 MB  | 14.2 ms   | 61.1 ms   | 18.0 MB  | 2.9×     |
| `fixtures/onpay/commission-invoice-dropship.html`        | 41.3 ms    | 148.2 ms   | 10.4 MB  | 14.3 ms   | 63.8 ms   | 17.2 MB  | 2.9×     |
| `fixtures/onpay/commission-invoice-employee.html`        | 39.3 ms    | 146.2 ms   | 10.7 MB  | 13.5 ms   | 63.3 ms   | 21.7 MB  | 2.9×     |
| `fixtures/onpay/courier-dhlec.html`                      | 1032.2 ms  | 1129.5 ms  | 19.2 MB  | 178.5 ms  | 227.6 ms  | 37.2 MB  | 5.8×     |
| `fixtures/onpay/courier-jtexpress-a6.html`               | 83.9 ms    | 188.8 ms   | 11.4 MB  | 21.8 ms   | 71.4 ms   | 21.7 MB  | 3.9×     |
| `fixtures/onpay/courier-ninjavan-a4.html`                | 1068.9 ms  | 1187.5 ms  | 20.4 MB  | 96.5 ms   | 146.1 ms  | 29.7 MB  | 11.1×    |
| `fixtures/onpay/courier-ninjavan-thermal.html`           | 1066.6 ms  | 1166.7 ms  | 20.4 MB  | 95.0 ms   | 144.3 ms  | 29.2 MB  | 11.2×    |
| `fixtures/onpay/courier-posmy-a4.html`                   | 493.2 ms   | 599.9 ms   | 14.0 MB  | 32.7 ms   | 80.9 ms   | 22.2 MB  | 15.1×    |
| `fixtures/onpay/courier-posmy-thermal.html`              | 453.4 ms   | 559.3 ms   | 15.0 MB  | 21.9 ms   | 69.2 ms   | 21.5 MB  | 20.7×    |
| `fixtures/onpay/invoice-10pages.html`                    | 1747.9 ms  | 1791.8 ms  | 32.1 MB  | 378.9 ms  | 459.2 ms  | 99.1 MB  | 4.6×     |
| `fixtures/onpay/invoice-40pages.html`                    | 12816.5 ms | 11212.1 ms | 173.6 MB | 2732.7 ms | 2937.4 ms | 393.9 MB | 4.7×     |
| `fixtures/onpay/invoice-long.html`                       | 694.9 ms   | 797.2 ms   | 13.8 MB  | 146.1 ms  | 204.8 ms  | 46.0 MB  | 4.8×     |
| `fixtures/onpay/invoice-manager.html`                    | 146.1 ms   | 255.2 ms   | 10.9 MB  | 34.8 ms   | 83.8 ms   | 21.7 MB  | 4.2×     |
| `fixtures/onpay/invoice-noimg.html`                      | 57.9 ms    | 163.7 ms   | 10.0 MB  | 18.0 ms   | 70.3 ms   | 18.0 MB  | 3.2×     |
| `fixtures/onpay/invoice-rgba.html`                       | 390.1 ms   | 496.3 ms   | 14.2 MB  | 81.7 ms   | 129.1 ms  | 26.2 MB  | 4.8×     |
| `fixtures/onpay/invoice.html`                            | 343.5 ms   | 450.3 ms   | 13.3 MB  | 66.1 ms   | 114.2 ms  | 26.0 MB  | 5.2×     |
| `fixtures/onpay/ticket.html`                             | 86.4 ms    | 188.6 ms   | 11.4 MB  | 11.2 ms   | 59.3 ms   | 17.7 MB  | 7.7×     |
| `fixtures/mylink/invoice-plain.html`                     | 343.3 ms   | 577.4 ms   | 17.5 MB  | 95.1 ms   | 149.7 ms  | 29.8 MB  | 3.6×     |
| `fixtures/mylink/invoice.html`                           | 353.9 ms   | 576.8 ms   | 16.1 MB  | 96.4 ms   | 151.1 ms  | 30.0 MB  | 3.7×     |
| `fixtures/onsend/einvoice-addon.html`                    | 546.8 ms   | 780.4 ms   | 20.6 MB  | 94.3 ms   | 152.4 ms  | 33.7 MB  | 5.8×     |
| `fixtures/onsend/einvoice.html`                          | 590.8 ms   | 815.3 ms   | 21.2 MB  | 99.0 ms   | 157.6 ms  | 34.0 MB  | 6.0×     |
| `fixtures/onsend/invoice-addon.html`                     | 517.7 ms   | 755.8 ms   | 19.4 MB  | 86.9 ms   | 140.1 ms  | 30.2 MB  | 6.0×     |
| `fixtures/onsend/invoice-free.html`                      | 538.5 ms   | 767.5 ms   | 19.6 MB  | 92.7 ms   | 147.8 ms  | 34.2 MB  | 5.8×     |
| `fixtures/onsend/invoice-pending.html`                   | 509.9 ms   | 735.2 ms   | 19.3 MB  | 87.0 ms   | 142.5 ms  | 29.7 MB  | 5.9×     |
| `fixtures/onsend/invoice.html`                           | 534.1 ms   | 756.9 ms   | 18.9 MB  | 92.8 ms   | 144.8 ms  | 34.2 MB  | 5.8×     |
| `fixtures/oncert/certificate-appreciation-portrait.html` | 11085.6 ms | 11202.3 ms | 189.0 MB | 155.9 ms  | 226.8 ms  | 41.7 MB  | 71.1×    |
| `fixtures/oncert/certificate-appreciation.html`          | 10896.8 ms | 11146.4 ms | 186.7 MB | 109.0 ms  | 260.5 ms  | 57.7 MB  | 99.9×    |
| `fixtures/oncert/certificate-jpeg.html`                  | 1099.3 ms  | 1206.0 ms  | 146.3 MB | 57.8 ms   | 109.2 ms  | 22.0 MB  | 19.0×    |
| `fixtures/oncert/certificate-portrait.html`              | 10521.3 ms | 10679.5 ms | 187.8 MB | 141.1 ms  | 289.0 ms  | 53.8 MB  | 74.6×    |
| `fixtures/oncert/certificate.html`                       | 10790.3 ms | 11103.1 ms | 187.8 MB | 176.1 ms  | 317.5 ms  | 53.5 MB  | 61.3×    |
| `fixtures/oncert/invoice-pending.html`                   | 580.2 ms   | 829.1 ms   | 21.0 MB  | 101.7 ms  | 158.5 ms  | 29.7 MB  | 5.7×     |
| `fixtures/oncert/invoice.html`                           | 586.5 ms   | 808.5 ms   | 18.4 MB  | 103.7 ms  | 160.5 ms  | 30.2 MB  | 5.7×     |

Geometric mean speed-up: **7.9×** over 32 fixtures; slowest fixture 2.9×. Goal: at least 5× on every fixture and on the mean.
