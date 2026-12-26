# Benchmark

Generated 2026-12-26 14:02 by `go run ./harness/cmd/bench -runs 21 -php-from harness/bench.md`. PHP 8.3.38 with OPcache (no JIT), stock dompdf 3.1.6. Warm median of 21 runs; cold is the first render in a fresh process. PHP columns from `harness/bench.md` (generated 2026-12-26 10:18); only Go was timed.

| Fixture                                                  | PHP warm   | PHP cold   | PHP peak | Go warm   | Go cold   | Go peak  | Speed-up |
| -------------------------------------------------------- | ---------- | ---------- | -------- | --------- | --------- | -------- | -------- |
| `fixtures/onpay/commission-invoice-affiliate.html`       | 41.3 ms    | 149.5 ms   | 10.4 MB  | 14.3 ms   | 61.4 ms   | 22.0 MB  | 2.9×     |
| `fixtures/onpay/commission-invoice-dropship.html`        | 41.3 ms    | 148.2 ms   | 10.4 MB  | 14.2 ms   | 60.9 ms   | 22.0 MB  | 2.9×     |
| `fixtures/onpay/commission-invoice-employee.html`        | 39.3 ms    | 146.2 ms   | 10.7 MB  | 13.6 ms   | 64.9 ms   | 21.7 MB  | 2.9×     |
| `fixtures/onpay/courier-dhlec.html`                      | 1032.2 ms  | 1129.5 ms  | 19.2 MB  | 176.8 ms  | 229.0 ms  | 38.0 MB  | 5.8×     |
| `fixtures/onpay/courier-jtexpress-a6.html`               | 83.9 ms    | 188.8 ms   | 11.4 MB  | 21.5 ms   | 69.1 ms   | 22.0 MB  | 3.9×     |
| `fixtures/onpay/courier-ninjavan-a4.html`                | 1068.9 ms  | 1187.5 ms  | 20.4 MB  | 96.9 ms   | 146.1 ms  | 30.2 MB  | 11.0×    |
| `fixtures/onpay/courier-ninjavan-thermal.html`           | 1066.6 ms  | 1166.7 ms  | 20.4 MB  | 94.9 ms   | 144.5 ms  | 30.5 MB  | 11.2×    |
| `fixtures/onpay/courier-posmy-a4.html`                   | 493.2 ms   | 599.9 ms   | 14.0 MB  | 32.4 ms   | 80.7 ms   | 26.2 MB  | 15.2×    |
| `fixtures/onpay/courier-posmy-thermal.html`              | 453.4 ms   | 559.3 ms   | 15.0 MB  | 21.4 ms   | 70.7 ms   | 21.5 MB  | 21.2×    |
| `fixtures/onpay/invoice-10pages.html`                    | 1747.9 ms  | 1791.8 ms  | 32.1 MB  | 382.4 ms  | 457.5 ms  | 95.1 MB  | 4.6×     |
| `fixtures/onpay/invoice-40pages.html`                    | 12816.5 ms | 11212.1 ms | 173.6 MB | 2678.4 ms | 2853.7 ms | 394.4 MB | 4.8×     |
| `fixtures/onpay/invoice-long.html`                       | 694.9 ms   | 797.2 ms   | 13.8 MB  | 143.7 ms  | 201.3 ms  | 46.7 MB  | 4.8×     |
| `fixtures/onpay/invoice-manager.html`                    | 146.1 ms   | 255.2 ms   | 10.9 MB  | 34.7 ms   | 83.8 ms   | 21.7 MB  | 4.2×     |
| `fixtures/onpay/invoice-noimg.html`                      | 57.9 ms    | 163.7 ms   | 10.0 MB  | 17.8 ms   | 65.2 ms   | 22.0 MB  | 3.3×     |
| `fixtures/onpay/invoice-rgba.html`                       | 390.1 ms   | 496.3 ms   | 14.2 MB  | 81.7 ms   | 130.3 ms  | 26.0 MB  | 4.8×     |
| `fixtures/onpay/invoice.html`                            | 343.5 ms   | 450.3 ms   | 13.3 MB  | 65.4 ms   | 115.7 ms  | 26.0 MB  | 5.2×     |
| `fixtures/onpay/ticket.html`                             | 86.4 ms    | 188.6 ms   | 11.4 MB  | 10.8 ms   | 58.5 ms   | 21.2 MB  | 8.0×     |
| `fixtures/mylink/invoice-plain.html`                     | 343.3 ms   | 577.4 ms   | 17.5 MB  | 94.7 ms   | 151.3 ms  | 30.0 MB  | 3.6×     |
| `fixtures/mylink/invoice.html`                           | 353.9 ms   | 576.8 ms   | 16.1 MB  | 96.2 ms   | 151.5 ms  | 30.0 MB  | 3.7×     |
| `fixtures/onsend/einvoice-addon.html`                    | 546.8 ms   | 780.4 ms   | 20.6 MB  | 94.7 ms   | 150.1 ms  | 30.0 MB  | 5.8×     |
| `fixtures/onsend/einvoice.html`                          | 590.8 ms   | 815.3 ms   | 21.2 MB  | 99.1 ms   | 156.3 ms  | 34.0 MB  | 6.0×     |
| `fixtures/onsend/invoice-addon.html`                     | 517.7 ms   | 755.8 ms   | 19.4 MB  | 88.0 ms   | 142.6 ms  | 29.5 MB  | 5.9×     |
| `fixtures/onsend/invoice-free.html`                      | 538.5 ms   | 767.5 ms   | 19.6 MB  | 93.8 ms   | 147.4 ms  | 34.5 MB  | 5.7×     |
| `fixtures/onsend/invoice-pending.html`                   | 509.9 ms   | 735.2 ms   | 19.3 MB  | 86.6 ms   | 142.3 ms  | 34.2 MB  | 5.9×     |
| `fixtures/onsend/invoice.html`                           | 534.1 ms   | 756.9 ms   | 18.9 MB  | 91.9 ms   | 149.4 ms  | 34.2 MB  | 5.8×     |
| `fixtures/oncert/certificate-appreciation-portrait.html` | 11085.6 ms | 11202.3 ms | 189.0 MB | 156.4 ms  | 225.5 ms  | 41.5 MB  | 70.9×    |
| `fixtures/oncert/certificate-appreciation.html`          | 10896.8 ms | 11146.4 ms | 186.7 MB | 108.3 ms  | 266.9 ms  | 54.0 MB  | 100.6×   |
| `fixtures/oncert/certificate-jpeg.html`                  | 1099.3 ms  | 1206.0 ms  | 146.3 MB | 57.7 ms   | 108.3 ms  | 21.5 MB  | 19.0×    |
| `fixtures/oncert/certificate-portrait.html`              | 10521.3 ms | 10679.5 ms | 187.8 MB | 142.1 ms  | 283.3 ms  | 58.0 MB  | 74.1×    |
| `fixtures/oncert/certificate.html`                       | 10790.3 ms | 11103.1 ms | 187.8 MB | 174.2 ms  | 321.4 ms  | 53.7 MB  | 61.9×    |
| `fixtures/oncert/invoice-pending.html`                   | 580.2 ms   | 829.1 ms   | 21.0 MB  | 102.6 ms  | 165.7 ms  | 30.0 MB  | 5.7×     |
| `fixtures/oncert/invoice.html`                           | 586.5 ms   | 808.5 ms   | 18.4 MB  | 103.4 ms  | 158.9 ms  | 30.2 MB  | 5.7×     |

Geometric mean speed-up: **8.0×** over 32 fixtures; slowest fixture 2.9×. Goal: at least 5× on every fixture and on the mean.
