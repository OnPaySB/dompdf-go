# Benchmark

Generated 2026-12-26 12:39 by `go run ./harness/cmd/bench -runs 21 -php-from harness/bench.md`. PHP 8.3.38 with OPcache (no JIT), stock dompdf 3.1.6. Warm median of 21 runs; cold is the first render in a fresh process. PHP columns from `harness/bench.md` (generated 2026-12-26 10:18); only Go was timed.

| Fixture                                                  | PHP warm   | PHP cold   | PHP peak | Go warm   | Go cold   | Go peak  | Speed-up |
| -------------------------------------------------------- | ---------- | ---------- | -------- | --------- | --------- | -------- | -------- |
| `fixtures/onpay/commission-invoice-affiliate.html`       | 41.3 ms    | 149.5 ms   | 10.4 MB  | 15.2 ms   | 63.7 ms   | 22.0 MB  | 2.7×     |
| `fixtures/onpay/commission-invoice-dropship.html`        | 41.3 ms    | 148.2 ms   | 10.4 MB  | 14.4 ms   | 64.2 ms   | 17.7 MB  | 2.9×     |
| `fixtures/onpay/commission-invoice-employee.html`        | 39.3 ms    | 146.2 ms   | 10.7 MB  | 14.1 ms   | 62.9 ms   | 18.0 MB  | 2.8×     |
| `fixtures/onpay/courier-dhlec.html`                      | 1032.2 ms  | 1129.5 ms  | 19.2 MB  | 180.6 ms  | 228.7 ms  | 42.0 MB  | 5.7×     |
| `fixtures/onpay/courier-jtexpress-a6.html`               | 83.9 ms    | 188.8 ms   | 11.4 MB  | 21.9 ms   | 74.2 ms   | 22.0 MB  | 3.8×     |
| `fixtures/onpay/courier-ninjavan-a4.html`                | 1068.9 ms  | 1187.5 ms  | 20.4 MB  | 97.9 ms   | 149.4 ms  | 29.7 MB  | 10.9×    |
| `fixtures/onpay/courier-ninjavan-thermal.html`           | 1066.6 ms  | 1166.7 ms  | 20.4 MB  | 98.7 ms   | 148.6 ms  | 30.2 MB  | 10.8×    |
| `fixtures/onpay/courier-posmy-a4.html`                   | 493.2 ms   | 599.9 ms   | 14.0 MB  | 35.0 ms   | 86.1 ms   | 21.7 MB  | 14.1×    |
| `fixtures/onpay/courier-posmy-thermal.html`              | 453.4 ms   | 559.3 ms   | 15.0 MB  | 23.6 ms   | 75.0 ms   | 22.0 MB  | 19.2×    |
| `fixtures/onpay/invoice-10pages.html`                    | 1747.9 ms  | 1791.8 ms  | 32.1 MB  | 394.7 ms  | 490.5 ms  | 99.3 MB  | 4.4×     |
| `fixtures/onpay/invoice-40pages.html`                    | 12816.5 ms | 11212.1 ms | 173.6 MB | 2872.3 ms | 3035.0 ms | 393.8 MB | 4.5×     |
| `fixtures/onpay/invoice-long.html`                       | 694.9 ms   | 797.2 ms   | 13.8 MB  | 148.2 ms  | 211.1 ms  | 42.2 MB  | 4.7×     |
| `fixtures/onpay/invoice-manager.html`                    | 146.1 ms   | 255.2 ms   | 10.9 MB  | 35.0 ms   | 84.5 ms   | 26.2 MB  | 4.2×     |
| `fixtures/onpay/invoice-noimg.html`                      | 57.9 ms    | 163.7 ms   | 10.0 MB  | 18.7 ms   | 65.6 ms   | 21.6 MB  | 3.1×     |
| `fixtures/onpay/invoice-rgba.html`                       | 390.1 ms   | 496.3 ms   | 14.2 MB  | 82.9 ms   | 130.8 ms  | 22.0 MB  | 4.7×     |
| `fixtures/onpay/invoice.html`                            | 343.5 ms   | 450.3 ms   | 13.3 MB  | 66.7 ms   | 119.3 ms  | 25.7 MB  | 5.2×     |
| `fixtures/onpay/ticket.html`                             | 86.4 ms    | 188.6 ms   | 11.4 MB  | 11.2 ms   | 59.8 ms   | 17.7 MB  | 7.7×     |
| `fixtures/mylink/invoice-plain.html`                     | 343.3 ms   | 577.4 ms   | 17.5 MB  | 95.3 ms   | 151.9 ms  | 30.0 MB  | 3.6×     |
| `fixtures/mylink/invoice.html`                           | 353.9 ms   | 576.8 ms   | 16.1 MB  | 103.7 ms  | 169.6 ms  | 30.3 MB  | 3.4×     |
| `fixtures/onsend/einvoice-addon.html`                    | 546.8 ms   | 780.4 ms   | 20.6 MB  | 99.4 ms   | 157.2 ms  | 34.5 MB  | 5.5×     |
| `fixtures/onsend/einvoice.html`                          | 590.8 ms   | 815.3 ms   | 21.2 MB  | 100.2 ms  | 159.1 ms  | 30.0 MB  | 5.9×     |
| `fixtures/onsend/invoice-addon.html`                     | 517.7 ms   | 755.8 ms   | 19.4 MB  | 88.4 ms   | 142.2 ms  | 30.0 MB  | 5.9×     |
| `fixtures/onsend/invoice-free.html`                      | 538.5 ms   | 767.5 ms   | 19.6 MB  | 95.2 ms   | 149.3 ms  | 34.0 MB  | 5.7×     |
| `fixtures/onsend/invoice-pending.html`                   | 509.9 ms   | 735.2 ms   | 19.3 MB  | 88.0 ms   | 142.8 ms  | 30.0 MB  | 5.8×     |
| `fixtures/onsend/invoice.html`                           | 534.1 ms   | 756.9 ms   | 18.9 MB  | 93.6 ms   | 147.4 ms  | 34.2 MB  | 5.7×     |
| `fixtures/oncert/certificate-appreciation-portrait.html` | 11085.6 ms | 11202.3 ms | 189.0 MB | 3002.9 ms | 3118.5 ms | 246.2 MB | 3.7×     |
| `fixtures/oncert/certificate-appreciation.html`          | 10896.8 ms | 11146.4 ms | 186.7 MB | 2986.7 ms | 3052.1 ms | 246.5 MB | 3.6×     |
| `fixtures/oncert/certificate-jpeg.html`                  | 1099.3 ms  | 1206.0 ms  | 146.3 MB | 995.0 ms  | 1074.6 ms | 201.7 MB | 1.1×     |
| `fixtures/oncert/certificate-portrait.html`              | 10521.3 ms | 10679.5 ms | 187.8 MB | 2700.8 ms | 2773.2 ms | 233.7 MB | 3.9×     |
| `fixtures/oncert/certificate.html`                       | 10790.3 ms | 11103.1 ms | 187.8 MB | 2753.4 ms | 2830.6 ms | 193.5 MB | 3.9×     |
| `fixtures/oncert/invoice-pending.html`                   | 580.2 ms   | 829.1 ms   | 21.0 MB  | 102.5 ms  | 159.0 ms  | 29.7 MB  | 5.7×     |
| `fixtures/oncert/invoice.html`                           | 586.5 ms   | 808.5 ms   | 18.4 MB  | 103.6 ms  | 158.8 ms  | 34.2 MB  | 5.7×     |

Geometric mean speed-up: **4.9×** over 32 fixtures; slowest fixture 1.1×. Goal: at least 5× on every fixture and on the mean.
