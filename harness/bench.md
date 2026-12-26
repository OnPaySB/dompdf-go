# Benchmark

Generated 2026-12-26 10:18 by `go run ./harness/cmd/bench -runs 21`. PHP 8.3.38 with OPcache (no JIT), stock dompdf 3.1.6. Warm median of 21 runs; cold is the first render in a fresh process.

| Fixture                                                  | PHP warm   | PHP cold   | PHP peak | Go warm   | Go cold   | Go peak  | Speed-up |
| -------------------------------------------------------- | ---------- | ---------- | -------- | --------- | --------- | -------- | -------- |
| `fixtures/onpay/commission-invoice-affiliate.html`       | 41.3 ms    | 149.5 ms   | 10.4 MB  | 14.5 ms   | 68.9 ms   | 18.2 MB  | 2.9×     |
| `fixtures/onpay/commission-invoice-dropship.html`        | 41.3 ms    | 148.2 ms   | 10.4 MB  | 14.3 ms   | 63.1 ms   | 21.7 MB  | 2.9×     |
| `fixtures/onpay/commission-invoice-employee.html`        | 39.3 ms    | 146.2 ms   | 10.7 MB  | 14.1 ms   | 66.7 ms   | 18.0 MB  | 2.8×     |
| `fixtures/onpay/courier-dhlec.html`                      | 1032.2 ms  | 1129.5 ms  | 19.2 MB  | 190.8 ms  | 240.6 ms  | 33.5 MB  | 5.4×     |
| `fixtures/onpay/courier-jtexpress-a6.html`               | 83.9 ms    | 188.8 ms   | 11.4 MB  | 23.4 ms   | 73.3 ms   | 21.7 MB  | 3.6×     |
| `fixtures/onpay/courier-ninjavan-a4.html`                | 1068.9 ms  | 1187.5 ms  | 20.4 MB  | 129.1 ms  | 176.4 ms  | 30.0 MB  | 8.3×     |
| `fixtures/onpay/courier-ninjavan-thermal.html`           | 1066.6 ms  | 1166.7 ms  | 20.4 MB  | 127.6 ms  | 177.7 ms  | 30.0 MB  | 8.4×     |
| `fixtures/onpay/courier-posmy-a4.html`                   | 493.2 ms   | 599.9 ms   | 14.0 MB  | 75.1 ms   | 124.7 ms  | 25.7 MB  | 6.6×     |
| `fixtures/onpay/courier-posmy-thermal.html`              | 453.4 ms   | 559.3 ms   | 15.0 MB  | 65.2 ms   | 113.6 ms  | 25.7 MB  | 7.0×     |
| `fixtures/onpay/invoice-10pages.html`                    | 1747.9 ms  | 1791.8 ms  | 32.1 MB  | 389.2 ms  | 457.4 ms  | 95.5 MB  | 4.5×     |
| `fixtures/onpay/invoice-40pages.html`                    | 12816.5 ms | 11212.1 ms | 173.6 MB | 2741.5 ms | 2900.7 ms | 401.8 MB | 4.7×     |
| `fixtures/onpay/invoice-long.html`                       | 694.9 ms   | 797.2 ms   | 13.8 MB  | 147.0 ms  | 205.0 ms  | 46.2 MB  | 4.7×     |
| `fixtures/onpay/invoice-manager.html`                    | 146.1 ms   | 255.2 ms   | 10.9 MB  | 34.9 ms   | 83.2 ms   | 25.7 MB  | 4.2×     |
| `fixtures/onpay/invoice-noimg.html`                      | 57.9 ms    | 163.7 ms   | 10.0 MB  | 18.6 ms   | 66.1 ms   | 18.2 MB  | 3.1×     |
| `fixtures/onpay/invoice-rgba.html`                       | 390.1 ms   | 496.3 ms   | 14.2 MB  | 82.0 ms   | 128.2 ms  | 26.2 MB  | 4.8×     |
| `fixtures/onpay/invoice.html`                            | 343.5 ms   | 450.3 ms   | 13.3 MB  | 66.2 ms   | 113.1 ms  | 26.0 MB  | 5.2×     |
| `fixtures/onpay/ticket.html`                             | 86.4 ms    | 188.6 ms   | 11.4 MB  | 17.5 ms   | 66.3 ms   | 18.0 MB  | 4.9×     |
| `fixtures/mylink/invoice-plain.html`                     | 343.3 ms   | 577.4 ms   | 17.5 MB  | 94.7 ms   | 154.6 ms  | 30.3 MB  | 3.6×     |
| `fixtures/mylink/invoice.html`                           | 353.9 ms   | 576.8 ms   | 16.1 MB  | 96.1 ms   | 163.5 ms  | 30.5 MB  | 3.7×     |
| `fixtures/onsend/einvoice-addon.html`                    | 546.8 ms   | 780.4 ms   | 20.6 MB  | 94.8 ms   | 157.6 ms  | 34.2 MB  | 5.8×     |
| `fixtures/onsend/einvoice.html`                          | 590.8 ms   | 815.3 ms   | 21.2 MB  | 102.1 ms  | 168.4 ms  | 30.0 MB  | 5.8×     |
| `fixtures/onsend/invoice-addon.html`                     | 517.7 ms   | 755.8 ms   | 19.4 MB  | 87.7 ms   | 152.8 ms  | 29.7 MB  | 5.9×     |
| `fixtures/onsend/invoice-free.html`                      | 538.5 ms   | 767.5 ms   | 19.6 MB  | 94.5 ms   | 158.5 ms  | 34.0 MB  | 5.7×     |
| `fixtures/onsend/invoice-pending.html`                   | 509.9 ms   | 735.2 ms   | 19.3 MB  | 87.2 ms   | 153.7 ms  | 33.5 MB  | 5.8×     |
| `fixtures/onsend/invoice.html`                           | 534.1 ms   | 756.9 ms   | 18.9 MB  | 92.9 ms   | 159.9 ms  | 34.5 MB  | 5.8×     |
| `fixtures/oncert/certificate-appreciation-portrait.html` | 11085.6 ms | 11202.3 ms | 189.0 MB | 3080.1 ms | 3160.5 ms | 254.1 MB | 3.6×     |
| `fixtures/oncert/certificate-appreciation.html`          | 10896.8 ms | 11146.4 ms | 186.7 MB | 3091.9 ms | 3126.9 ms | 226.1 MB | 3.5×     |
| `fixtures/oncert/certificate-jpeg.html`                  | 1099.3 ms  | 1206.0 ms  | 146.3 MB | 989.5 ms  | 1069.0 ms | 218.0 MB | 1.1×     |
| `fixtures/oncert/certificate-portrait.html`              | 10521.3 ms | 10679.5 ms | 187.8 MB | 2803.5 ms | 2833.3 ms | 225.7 MB | 3.8×     |
| `fixtures/oncert/certificate.html`                       | 10790.3 ms | 11103.1 ms | 187.8 MB | 2872.1 ms | 2932.6 ms | 234.2 MB | 3.8×     |
| `fixtures/oncert/invoice-pending.html`                   | 580.2 ms   | 829.1 ms   | 21.0 MB  | 102.8 ms  | 167.5 ms  | 29.7 MB  | 5.6×     |
| `fixtures/oncert/invoice.html`                           | 586.5 ms   | 808.5 ms   | 18.4 MB  | 103.3 ms  | 178.5 ms  | 34.0 MB  | 5.7×     |

Geometric mean speed-up: **4.5×** over 32 fixtures; slowest fixture 1.1×. Goal: at least 5× on every fixture and on the mean.
