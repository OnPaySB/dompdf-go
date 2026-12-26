# Benchmark

Generated 2026-12-26 17:29 by `go run ./harness/cmd/bench -runs 21 -php-from harness/bench.md`. PHP 8.3.38 with OPcache (no JIT), stock dompdf 3.1.6. Warm median of 21 runs; cold is the first render in a fresh process. PHP columns from `harness/bench.md` (generated 2026-12-26 10:18); only Go was timed.

| Fixture                                                  | PHP warm   | PHP cold   | PHP peak | Go warm   | Go cold   | Go peak  | Speed-up |
| -------------------------------------------------------- | ---------- | ---------- | -------- | --------- | --------- | -------- | -------- |
| `fixtures/onpay/commission-invoice-affiliate.html`       | 41.3 ms    | 149.5 ms   | 10.4 MB  | 7.6 ms    | 56.6 ms   | 18.0 MB  | 5.4×     |
| `fixtures/onpay/commission-invoice-dropship.html`        | 41.3 ms    | 148.2 ms   | 10.4 MB  | 8.0 ms    | 57.1 ms   | 17.2 MB  | 5.2×     |
| `fixtures/onpay/commission-invoice-employee.html`        | 39.3 ms    | 146.2 ms   | 10.7 MB  | 7.2 ms    | 55.2 ms   | 21.7 MB  | 5.5×     |
| `fixtures/onpay/courier-dhlec.html`                      | 1032.2 ms  | 1129.5 ms  | 19.2 MB  | 174.4 ms  | 221.8 ms  | 33.0 MB  | 5.9×     |
| `fixtures/onpay/courier-jtexpress-a6.html`               | 83.9 ms    | 188.8 ms   | 11.4 MB  | 14.2 ms   | 64.7 ms   | 21.7 MB  | 5.9×     |
| `fixtures/onpay/courier-ninjavan-a4.html`                | 1068.9 ms  | 1187.5 ms  | 20.4 MB  | 90.4 ms   | 141.3 ms  | 30.0 MB  | 11.8×    |
| `fixtures/onpay/courier-ninjavan-thermal.html`           | 1066.6 ms  | 1166.7 ms  | 20.4 MB  | 88.8 ms   | 159.7 ms  | 29.7 MB  | 12.0×    |
| `fixtures/onpay/courier-posmy-a4.html`                   | 493.2 ms   | 599.9 ms   | 14.0 MB  | 21.1 ms   | 74.6 ms   | 22.0 MB  | 23.4×    |
| `fixtures/onpay/courier-posmy-thermal.html`              | 453.4 ms   | 559.3 ms   | 15.0 MB  | 14.3 ms   | 63.1 ms   | 18.2 MB  | 31.8×    |
| `fixtures/onpay/invoice-10pages.html`                    | 1747.9 ms  | 1791.8 ms  | 32.1 MB  | 246.2 ms  | 313.7 ms  | 71.2 MB  | 7.1×     |
| `fixtures/onpay/invoice-40pages.html`                    | 12816.5 ms | 11212.1 ms | 173.6 MB | 1721.0 ms | 1861.2 ms | 299.3 MB | 7.4×     |
| `fixtures/onpay/invoice-long.html`                       | 694.9 ms   | 797.2 ms   | 13.8 MB  | 105.3 ms  | 169.7 ms  | 38.5 MB  | 6.6×     |
| `fixtures/onpay/invoice-manager.html`                    | 146.1 ms   | 255.2 ms   | 10.9 MB  | 27.2 ms   | 82.9 ms   | 18.2 MB  | 5.4×     |
| `fixtures/onpay/invoice-noimg.html`                      | 57.9 ms    | 163.7 ms   | 10.0 MB  | 10.3 ms   | 61.2 ms   | 18.0 MB  | 5.6×     |
| `fixtures/onpay/invoice-rgba.html`                       | 390.1 ms   | 496.3 ms   | 14.2 MB  | 80.2 ms   | 128.9 ms  | 22.2 MB  | 4.9×     |
| `fixtures/onpay/invoice.html`                            | 343.5 ms   | 450.3 ms   | 13.3 MB  | 61.0 ms   | 113.8 ms  | 25.7 MB  | 5.6×     |
| `fixtures/onpay/ticket.html`                             | 86.4 ms    | 188.6 ms   | 11.4 MB  | 5.8 ms    | 55.2 ms   | 21.7 MB  | 14.8×    |
| `fixtures/mylink/invoice-plain.html`                     | 343.3 ms   | 577.4 ms   | 17.5 MB  | 90.5 ms   | 142.6 ms  | 25.5 MB  | 3.8×     |
| `fixtures/mylink/invoice.html`                           | 353.9 ms   | 576.8 ms   | 16.1 MB  | 92.2 ms   | 152.0 ms  | 30.0 MB  | 3.8×     |
| `fixtures/onsend/einvoice-addon.html`                    | 546.8 ms   | 780.4 ms   | 20.6 MB  | 85.3 ms   | 138.9 ms  | 34.5 MB  | 6.4×     |
| `fixtures/onsend/einvoice.html`                          | 590.8 ms   | 815.3 ms   | 21.2 MB  | 91.6 ms   | 162.9 ms  | 33.7 MB  | 6.5×     |
| `fixtures/onsend/invoice-addon.html`                     | 517.7 ms   | 755.8 ms   | 19.4 MB  | 87.8 ms   | 135.7 ms  | 29.5 MB  | 5.9×     |
| `fixtures/onsend/invoice-free.html`                      | 538.5 ms   | 767.5 ms   | 19.6 MB  | 84.9 ms   | 149.1 ms  | 30.0 MB  | 6.3×     |
| `fixtures/onsend/invoice-pending.html`                   | 509.9 ms   | 735.2 ms   | 19.3 MB  | 80.5 ms   | 134.3 ms  | 29.7 MB  | 6.3×     |
| `fixtures/onsend/invoice.html`                           | 534.1 ms   | 756.9 ms   | 18.9 MB  | 83.5 ms   | 141.2 ms  | 29.7 MB  | 6.4×     |
| `fixtures/oncert/certificate-appreciation-portrait.html` | 11085.6 ms | 11202.3 ms | 189.0 MB | 154.0 ms  | 229.4 ms  | 41.5 MB  | 72.0×    |
| `fixtures/oncert/certificate-appreciation.html`          | 10896.8 ms | 11146.4 ms | 186.7 MB | 107.2 ms  | 252.7 ms  | 57.5 MB  | 101.6×   |
| `fixtures/oncert/certificate-jpeg.html`                  | 1099.3 ms  | 1206.0 ms  | 146.3 MB | 54.4 ms   | 108.1 ms  | 25.2 MB  | 20.2×    |
| `fixtures/oncert/certificate-portrait.html`              | 10521.3 ms | 10679.5 ms | 187.8 MB | 137.6 ms  | 280.4 ms  | 53.7 MB  | 76.5×    |
| `fixtures/oncert/certificate.html`                       | 10790.3 ms | 11103.1 ms | 187.8 MB | 171.5 ms  | 309.7 ms  | 54.0 MB  | 62.9×    |
| `fixtures/oncert/invoice-pending.html`                   | 580.2 ms   | 829.1 ms   | 21.0 MB  | 100.1 ms  | 154.8 ms  | 30.0 MB  | 5.8×     |
| `fixtures/oncert/invoice.html`                           | 586.5 ms   | 808.5 ms   | 18.4 MB  | 97.0 ms   | 154.8 ms  | 29.5 MB  | 6.0×     |

Geometric mean speed-up: **9.8×** over 32 fixtures; slowest fixture 3.8×. Goal: at least 5× on every fixture and on the mean.
