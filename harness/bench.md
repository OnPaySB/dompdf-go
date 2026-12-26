# Benchmark

Generated 2026-12-26 13:33 by `go run ./harness/cmd/bench -runs 21 -php-from harness/bench.md`. PHP 8.3.38 with OPcache (no JIT), stock dompdf 3.1.6. Warm median of 21 runs; cold is the first render in a fresh process. PHP columns from `harness/bench.md` (generated 2026-12-26 10:18); only Go was timed.

| Fixture                                                  | PHP warm   | PHP cold   | PHP peak | Go warm   | Go cold   | Go peak  | Speed-up |
| -------------------------------------------------------- | ---------- | ---------- | -------- | --------- | --------- | -------- | -------- |
| `fixtures/onpay/commission-invoice-affiliate.html`       | 41.3 ms    | 149.5 ms   | 10.4 MB  | 14.4 ms   | 62.3 ms   | 21.5 MB  | 2.9×     |
| `fixtures/onpay/commission-invoice-dropship.html`        | 41.3 ms    | 148.2 ms   | 10.4 MB  | 14.4 ms   | 64.8 ms   | 18.2 MB  | 2.9×     |
| `fixtures/onpay/commission-invoice-employee.html`        | 39.3 ms    | 146.2 ms   | 10.7 MB  | 14.0 ms   | 61.8 ms   | 17.7 MB  | 2.8×     |
| `fixtures/onpay/courier-dhlec.html`                      | 1032.2 ms  | 1129.5 ms  | 19.2 MB  | 182.6 ms  | 260.3 ms  | 37.2 MB  | 5.7×     |
| `fixtures/onpay/courier-jtexpress-a6.html`               | 83.9 ms    | 188.8 ms   | 11.4 MB  | 23.2 ms   | 72.5 ms   | 22.0 MB  | 3.6×     |
| `fixtures/onpay/courier-ninjavan-a4.html`                | 1068.9 ms  | 1187.5 ms  | 20.4 MB  | 101.3 ms  | 146.8 ms  | 30.0 MB  | 10.5×    |
| `fixtures/onpay/courier-ninjavan-thermal.html`           | 1066.6 ms  | 1166.7 ms  | 20.4 MB  | 96.4 ms   | 149.7 ms  | 30.0 MB  | 11.1×    |
| `fixtures/onpay/courier-posmy-a4.html`                   | 493.2 ms   | 599.9 ms   | 14.0 MB  | 33.0 ms   | 87.8 ms   | 22.0 MB  | 15.0×    |
| `fixtures/onpay/courier-posmy-thermal.html`              | 453.4 ms   | 559.3 ms   | 15.0 MB  | 22.3 ms   | 70.7 ms   | 22.2 MB  | 20.4×    |
| `fixtures/onpay/invoice-10pages.html`                    | 1747.9 ms  | 1791.8 ms  | 32.1 MB  | 395.4 ms  | 475.4 ms  | 91.5 MB  | 4.4×     |
| `fixtures/onpay/invoice-40pages.html`                    | 12816.5 ms | 11212.1 ms | 173.6 MB | 2813.5 ms | 3078.1 ms | 394.2 MB | 4.6×     |
| `fixtures/onpay/invoice-long.html`                       | 694.9 ms   | 797.2 ms   | 13.8 MB  | 147.4 ms  | 202.8 ms  | 46.2 MB  | 4.7×     |
| `fixtures/onpay/invoice-manager.html`                    | 146.1 ms   | 255.2 ms   | 10.9 MB  | 35.2 ms   | 85.2 ms   | 22.0 MB  | 4.2×     |
| `fixtures/onpay/invoice-noimg.html`                      | 57.9 ms    | 163.7 ms   | 10.0 MB  | 18.3 ms   | 66.0 ms   | 22.2 MB  | 3.2×     |
| `fixtures/onpay/invoice-rgba.html`                       | 390.1 ms   | 496.3 ms   | 14.2 MB  | 82.6 ms   | 134.8 ms  | 26.5 MB  | 4.7×     |
| `fixtures/onpay/invoice.html`                            | 343.5 ms   | 450.3 ms   | 13.3 MB  | 66.2 ms   | 116.4 ms  | 26.2 MB  | 5.2×     |
| `fixtures/onpay/ticket.html`                             | 86.4 ms    | 188.6 ms   | 11.4 MB  | 11.1 ms   | 58.6 ms   | 17.2 MB  | 7.8×     |
| `fixtures/mylink/invoice-plain.html`                     | 343.3 ms   | 577.4 ms   | 17.5 MB  | 94.8 ms   | 148.2 ms  | 30.0 MB  | 3.6×     |
| `fixtures/mylink/invoice.html`                           | 353.9 ms   | 576.8 ms   | 16.1 MB  | 97.6 ms   | 152.3 ms  | 34.0 MB  | 3.6×     |
| `fixtures/onsend/einvoice-addon.html`                    | 546.8 ms   | 780.4 ms   | 20.6 MB  | 97.2 ms   | 152.2 ms  | 34.2 MB  | 5.6×     |
| `fixtures/onsend/einvoice.html`                          | 590.8 ms   | 815.3 ms   | 21.2 MB  | 101.4 ms  | 160.0 ms  | 34.0 MB  | 5.8×     |
| `fixtures/onsend/invoice-addon.html`                     | 517.7 ms   | 755.8 ms   | 19.4 MB  | 87.9 ms   | 144.4 ms  | 30.2 MB  | 5.9×     |
| `fixtures/onsend/invoice-free.html`                      | 538.5 ms   | 767.5 ms   | 19.6 MB  | 94.4 ms   | 150.0 ms  | 29.5 MB  | 5.7×     |
| `fixtures/onsend/invoice-pending.html`                   | 509.9 ms   | 735.2 ms   | 19.3 MB  | 87.0 ms   | 141.3 ms  | 30.0 MB  | 5.9×     |
| `fixtures/onsend/invoice.html`                           | 534.1 ms   | 756.9 ms   | 18.9 MB  | 92.6 ms   | 148.1 ms  | 30.2 MB  | 5.8×     |
| `fixtures/oncert/certificate-appreciation-portrait.html` | 11085.6 ms | 11202.3 ms | 189.0 MB | 156.3 ms  | 230.5 ms  | 42.0 MB  | 70.9×    |
| `fixtures/oncert/certificate-appreciation.html`          | 10896.8 ms | 11146.4 ms | 186.7 MB | 109.0 ms  | 266.1 ms  | 57.7 MB  | 100.0×   |
| `fixtures/oncert/certificate-jpeg.html`                  | 1099.3 ms  | 1206.0 ms  | 146.3 MB | 58.7 ms   | 108.5 ms  | 25.5 MB  | 18.7×    |
| `fixtures/oncert/certificate-portrait.html`              | 10521.3 ms | 10679.5 ms | 187.8 MB | 140.9 ms  | 281.3 ms  | 53.7 MB  | 74.7×    |
| `fixtures/oncert/certificate.html`                       | 10790.3 ms | 11103.1 ms | 187.8 MB | 175.1 ms  | 316.5 ms  | 54.0 MB  | 61.6×    |
| `fixtures/oncert/invoice-pending.html`                   | 580.2 ms   | 829.1 ms   | 21.0 MB  | 102.7 ms  | 155.9 ms  | 34.0 MB  | 5.7×     |
| `fixtures/oncert/invoice.html`                           | 586.5 ms   | 808.5 ms   | 18.4 MB  | 104.1 ms  | 159.1 ms  | 29.7 MB  | 5.6×     |

Geometric mean speed-up: **7.8×** over 32 fixtures; slowest fixture 2.8×. Goal: at least 5× on every fixture and on the mean.
