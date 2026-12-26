# Benchmark

Generated 2026-12-26 15:06 by `go run ./harness/cmd/bench -runs 21 -php-from harness/bench.md`. PHP 8.3.38 with OPcache (no JIT), stock dompdf 3.1.6. Warm median of 21 runs; cold is the first render in a fresh process. PHP columns from `harness/bench.md` (generated 2026-12-26 10:18); only Go was timed.

| Fixture                                                  | PHP warm   | PHP cold   | PHP peak | Go warm   | Go cold   | Go peak  | Speed-up |
| -------------------------------------------------------- | ---------- | ---------- | -------- | --------- | --------- | -------- | -------- |
| `fixtures/onpay/commission-invoice-affiliate.html`       | 41.3 ms    | 149.5 ms   | 10.4 MB  | 14.9 ms   | 62.6 ms   | 17.5 MB  | 2.8×     |
| `fixtures/onpay/commission-invoice-dropship.html`        | 41.3 ms    | 148.2 ms   | 10.4 MB  | 14.4 ms   | 64.9 ms   | 17.7 MB  | 2.9×     |
| `fixtures/onpay/commission-invoice-employee.html`        | 39.3 ms    | 146.2 ms   | 10.7 MB  | 13.6 ms   | 61.1 ms   | 22.2 MB  | 2.9×     |
| `fixtures/onpay/courier-dhlec.html`                      | 1032.2 ms  | 1129.5 ms  | 19.2 MB  | 183.6 ms  | 233.2 ms  | 37.5 MB  | 5.6×     |
| `fixtures/onpay/courier-jtexpress-a6.html`               | 83.9 ms    | 188.8 ms   | 11.4 MB  | 22.2 ms   | 75.1 ms   | 22.0 MB  | 3.8×     |
| `fixtures/onpay/courier-ninjavan-a4.html`                | 1068.9 ms  | 1187.5 ms  | 20.4 MB  | 101.4 ms  | 146.0 ms  | 29.5 MB  | 10.5×    |
| `fixtures/onpay/courier-ninjavan-thermal.html`           | 1066.6 ms  | 1166.7 ms  | 20.4 MB  | 97.8 ms   | 150.4 ms  | 29.5 MB  | 10.9×    |
| `fixtures/onpay/courier-posmy-a4.html`                   | 493.2 ms   | 599.9 ms   | 14.0 MB  | 34.2 ms   | 81.3 ms   | 22.0 MB  | 14.4×    |
| `fixtures/onpay/courier-posmy-thermal.html`              | 453.4 ms   | 559.3 ms   | 15.0 MB  | 22.6 ms   | 69.5 ms   | 21.7 MB  | 20.0×    |
| `fixtures/onpay/invoice-10pages.html`                    | 1747.9 ms  | 1791.8 ms  | 32.1 MB  | 396.4 ms  | 469.8 ms  | 100.0 MB | 4.4×     |
| `fixtures/onpay/invoice-40pages.html`                    | 12816.5 ms | 11212.1 ms | 173.6 MB | 2743.2 ms | 3041.3 ms | 397.6 MB | 4.7×     |
| `fixtures/onpay/invoice-long.html`                       | 694.9 ms   | 797.2 ms   | 13.8 MB  | 144.8 ms  | 203.2 ms  | 46.3 MB  | 4.8×     |
| `fixtures/onpay/invoice-manager.html`                    | 146.1 ms   | 255.2 ms   | 10.9 MB  | 34.5 ms   | 82.8 ms   | 22.0 MB  | 4.2×     |
| `fixtures/onpay/invoice-noimg.html`                      | 57.9 ms    | 163.7 ms   | 10.0 MB  | 17.8 ms   | 67.2 ms   | 21.7 MB  | 3.3×     |
| `fixtures/onpay/invoice-rgba.html`                       | 390.1 ms   | 496.3 ms   | 14.2 MB  | 82.3 ms   | 130.0 ms  | 26.2 MB  | 4.7×     |
| `fixtures/onpay/invoice.html`                            | 343.5 ms   | 450.3 ms   | 13.3 MB  | 68.2 ms   | 114.4 ms  | 26.2 MB  | 5.0×     |
| `fixtures/onpay/ticket.html`                             | 86.4 ms    | 188.6 ms   | 11.4 MB  | 11.4 ms   | 59.0 ms   | 17.5 MB  | 7.6×     |
| `fixtures/mylink/invoice-plain.html`                     | 343.3 ms   | 577.4 ms   | 17.5 MB  | 97.8 ms   | 154.5 ms  | 30.0 MB  | 3.5×     |
| `fixtures/mylink/invoice.html`                           | 353.9 ms   | 576.8 ms   | 16.1 MB  | 99.8 ms   | 158.4 ms  | 29.8 MB  | 3.5×     |
| `fixtures/onsend/einvoice-addon.html`                    | 546.8 ms   | 780.4 ms   | 20.6 MB  | 95.6 ms   | 170.1 ms  | 34.2 MB  | 5.7×     |
| `fixtures/onsend/einvoice.html`                          | 590.8 ms   | 815.3 ms   | 21.2 MB  | 104.5 ms  | 154.6 ms  | 33.7 MB  | 5.7×     |
| `fixtures/onsend/invoice-addon.html`                     | 517.7 ms   | 755.8 ms   | 19.4 MB  | 94.9 ms   | 144.9 ms  | 29.7 MB  | 5.5×     |
| `fixtures/onsend/invoice-free.html`                      | 538.5 ms   | 767.5 ms   | 19.6 MB  | 95.8 ms   | 154.0 ms  | 34.5 MB  | 5.6×     |
| `fixtures/onsend/invoice-pending.html`                   | 509.9 ms   | 735.2 ms   | 19.3 MB  | 88.8 ms   | 144.8 ms  | 29.7 MB  | 5.7×     |
| `fixtures/onsend/invoice.html`                           | 534.1 ms   | 756.9 ms   | 18.9 MB  | 94.1 ms   | 148.8 ms  | 30.2 MB  | 5.7×     |
| `fixtures/oncert/certificate-appreciation-portrait.html` | 11085.6 ms | 11202.3 ms | 189.0 MB | 157.0 ms  | 232.4 ms  | 46.2 MB  | 70.6×    |
| `fixtures/oncert/certificate-appreciation.html`          | 10896.8 ms | 11146.4 ms | 186.7 MB | 110.0 ms  | 259.9 ms  | 54.0 MB  | 99.1×    |
| `fixtures/oncert/certificate-jpeg.html`                  | 1099.3 ms  | 1206.0 ms  | 146.3 MB | 59.0 ms   | 114.4 ms  | 25.7 MB  | 18.6×    |
| `fixtures/oncert/certificate-portrait.html`              | 10521.3 ms | 10679.5 ms | 187.8 MB | 146.1 ms  | 294.9 ms  | 58.1 MB  | 72.0×    |
| `fixtures/oncert/certificate.html`                       | 10790.3 ms | 11103.1 ms | 187.8 MB | 175.0 ms  | 332.0 ms  | 50.0 MB  | 61.6×    |
| `fixtures/oncert/invoice-pending.html`                   | 580.2 ms   | 829.1 ms   | 21.0 MB  | 102.5 ms  | 157.8 ms  | 30.0 MB  | 5.7×     |
| `fixtures/oncert/invoice.html`                           | 586.5 ms   | 808.5 ms   | 18.4 MB  | 104.0 ms  | 159.9 ms  | 30.2 MB  | 5.6×     |

Geometric mean speed-up: **7.8×** over 32 fixtures; slowest fixture 2.8×. Goal: at least 5× on every fixture and on the mean.
