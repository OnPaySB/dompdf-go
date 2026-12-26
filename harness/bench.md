# Benchmark

Generated 2026-12-26 17:54 by `go run ./harness/cmd/bench -runs 21 -php-from harness/bench.md`. PHP 8.3.38 with OPcache (no JIT), stock dompdf 3.1.6. Warm median of 21 runs; cold is the first render in a fresh process. PHP columns from `harness/bench.md` (generated 2026-12-26 10:18); only Go was timed.

| Fixture                                                  | PHP warm   | PHP cold   | PHP peak | Go warm   | Go cold   | Go peak  | Speed-up |
| -------------------------------------------------------- | ---------- | ---------- | -------- | --------- | --------- | -------- | -------- |
| `fixtures/onpay/commission-invoice-affiliate.html`       | 41.3 ms    | 149.5 ms   | 10.4 MB  | 7.9 ms    | 59.9 ms   | 18.2 MB  | 5.2×     |
| `fixtures/onpay/commission-invoice-dropship.html`        | 41.3 ms    | 148.2 ms   | 10.4 MB  | 8.1 ms    | 62.1 ms   | 21.2 MB  | 5.1×     |
| `fixtures/onpay/commission-invoice-employee.html`        | 39.3 ms    | 146.2 ms   | 10.7 MB  | 7.2 ms    | 60.3 ms   | 17.5 MB  | 5.4×     |
| `fixtures/onpay/courier-dhlec.html`                      | 1032.2 ms  | 1129.5 ms  | 19.2 MB  | 15.2 ms   | 226.2 ms  | 33.7 MB  | 68.0×    |
| `fixtures/onpay/courier-jtexpress-a6.html`               | 83.9 ms    | 188.8 ms   | 11.4 MB  | 13.7 ms   | 72.0 ms   | 21.5 MB  | 6.1×     |
| `fixtures/onpay/courier-ninjavan-a4.html`                | 1068.9 ms  | 1187.5 ms  | 20.4 MB  | 13.3 ms   | 144.3 ms  | 30.0 MB  | 80.1×    |
| `fixtures/onpay/courier-ninjavan-thermal.html`           | 1066.6 ms  | 1166.7 ms  | 20.4 MB  | 13.6 ms   | 141.2 ms  | 26.0 MB  | 78.2×    |
| `fixtures/onpay/courier-posmy-a4.html`                   | 493.2 ms   | 599.9 ms   | 14.0 MB  | 21.6 ms   | 73.4 ms   | 22.0 MB  | 22.8×    |
| `fixtures/onpay/courier-posmy-thermal.html`              | 453.4 ms   | 559.3 ms   | 15.0 MB  | 14.8 ms   | 66.6 ms   | 22.0 MB  | 30.7×    |
| `fixtures/onpay/invoice-10pages.html`                    | 1747.9 ms  | 1791.8 ms  | 32.1 MB  | 215.2 ms  | 331.3 ms  | 71.2 MB  | 8.1×     |
| `fixtures/onpay/invoice-40pages.html`                    | 12816.5 ms | 11212.1 ms | 173.6 MB | 1678.5 ms | 1886.3 ms | 307.6 MB | 7.6×     |
| `fixtures/onpay/invoice-long.html`                       | 694.9 ms   | 797.2 ms   | 13.8 MB  | 68.6 ms   | 162.7 ms  | 38.5 MB  | 10.1×    |
| `fixtures/onpay/invoice-manager.html`                    | 146.1 ms   | 255.2 ms   | 10.9 MB  | 12.4 ms   | 79.3 ms   | 21.7 MB  | 11.8×    |
| `fixtures/onpay/invoice-noimg.html`                      | 57.9 ms    | 163.7 ms   | 10.0 MB  | 9.7 ms    | 81.7 ms   | 21.7 MB  | 6.0×     |
| `fixtures/onpay/invoice-rgba.html`                       | 390.1 ms   | 496.3 ms   | 14.2 MB  | 22.2 ms   | 131.6 ms  | 21.7 MB  | 17.6×    |
| `fixtures/onpay/invoice.html`                            | 343.5 ms   | 450.3 ms   | 13.3 MB  | 20.3 ms   | 111.3 ms  | 21.7 MB  | 17.0×    |
| `fixtures/onpay/ticket.html`                             | 86.4 ms    | 188.6 ms   | 11.4 MB  | 6.3 ms    | 55.2 ms   | 17.4 MB  | 13.7×    |
| `fixtures/mylink/invoice-plain.html`                     | 343.3 ms   | 577.4 ms   | 17.5 MB  | 64.5 ms   | 145.7 ms  | 30.0 MB  | 5.3×     |
| `fixtures/mylink/invoice.html`                           | 353.9 ms   | 576.8 ms   | 16.1 MB  | 65.6 ms   | 145.2 ms  | 29.7 MB  | 5.4×     |
| `fixtures/onsend/einvoice-addon.html`                    | 546.8 ms   | 780.4 ms   | 20.6 MB  | 44.6 ms   | 146.4 ms  | 30.2 MB  | 12.3×    |
| `fixtures/onsend/einvoice.html`                          | 590.8 ms   | 815.3 ms   | 21.2 MB  | 48.9 ms   | 145.0 ms  | 34.0 MB  | 12.1×    |
| `fixtures/onsend/invoice-addon.html`                     | 517.7 ms   | 755.8 ms   | 19.4 MB  | 40.7 ms   | 133.5 ms  | 25.7 MB  | 12.7×    |
| `fixtures/onsend/invoice-free.html`                      | 538.5 ms   | 767.5 ms   | 19.6 MB  | 45.0 ms   | 141.9 ms  | 34.2 MB  | 12.0×    |
| `fixtures/onsend/invoice-pending.html`                   | 509.9 ms   | 735.2 ms   | 19.3 MB  | 41.7 ms   | 147.2 ms  | 26.2 MB  | 12.2×    |
| `fixtures/onsend/invoice.html`                           | 534.1 ms   | 756.9 ms   | 18.9 MB  | 44.3 ms   | 145.0 ms  | 29.7 MB  | 12.0×    |
| `fixtures/oncert/certificate-appreciation-portrait.html` | 11085.6 ms | 11202.3 ms | 189.0 MB | 90.6 ms   | 227.7 ms  | 41.2 MB  | 122.3×   |
| `fixtures/oncert/certificate-appreciation.html`          | 10896.8 ms | 11146.4 ms | 186.7 MB | 77.2 ms   | 261.5 ms  | 57.7 MB  | 141.2×   |
| `fixtures/oncert/certificate-jpeg.html`                  | 1099.3 ms  | 1206.0 ms  | 146.3 MB | 55.4 ms   | 110.3 ms  | 25.7 MB  | 19.8×    |
| `fixtures/oncert/certificate-portrait.html`              | 10521.3 ms | 10679.5 ms | 187.8 MB | 75.9 ms   | 280.9 ms  | 53.5 MB  | 138.7×   |
| `fixtures/oncert/certificate.html`                       | 10790.3 ms | 11103.1 ms | 187.8 MB | 78.9 ms   | 316.7 ms  | 53.7 MB  | 136.8×   |
| `fixtures/oncert/invoice-pending.html`                   | 580.2 ms   | 829.1 ms   | 21.0 MB  | 40.6 ms   | 166.8 ms  | 30.0 MB  | 14.3×    |
| `fixtures/oncert/invoice.html`                           | 586.5 ms   | 808.5 ms   | 18.4 MB  | 40.2 ms   | 153.2 ms  | 30.0 MB  | 14.6×    |

Geometric mean speed-up: **17.5×** over 32 fixtures; slowest fixture 5.1×. Goal: at least 5× on every fixture and on the mean.
