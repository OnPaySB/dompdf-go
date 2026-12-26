# Benchmark

Generated 2026-12-16 16:12 by `go run ./harness/cmd/bench -runs 21`. PHP 8.3.37 with OPcache (no JIT), stock dompdf 3.1.6. Warm median of 21 runs; cold is the first render in a fresh process.

| Fixture                                                  | PHP warm   | PHP cold   | PHP peak | Go warm   | Go cold   | Go peak  | Speed-up |
| -------------------------------------------------------- | ---------- | ---------- | -------- | --------- | --------- | -------- | -------- |
| `fixtures/onpay/commission-invoice-affiliate.html`       | 47.0 ms    | 161.9 ms   | 10.3 MB  | 14.6 ms   | 62.4 ms   | 21.7 MB  | 3.2×     |
| `fixtures/onpay/commission-invoice-dropship.html`        | 46.8 ms    | 158.9 ms   | 10.3 MB  | 15.1 ms   | 66.7 ms   | 18.2 MB  | 3.1×     |
| `fixtures/onpay/commission-invoice-employee.html`        | 44.1 ms    | 155.0 ms   | 10.6 MB  | 14.5 ms   | 61.8 ms   | 17.7 MB  | 3.0×     |
| `fixtures/onpay/courier-dhlec.html`                      | 1055.9 ms  | 1149.6 ms  | 19.2 MB  | 191.3 ms  | 239.4 ms  | 37.0 MB  | 5.5×     |
| `fixtures/onpay/courier-jtexpress-a6.html`               | 90.0 ms    | 200.4 ms   | 11.4 MB  | 23.6 ms   | 71.6 ms   | 17.7 MB  | 3.8×     |
| `fixtures/onpay/courier-ninjavan-a4.html`                | 1047.4 ms  | 1164.6 ms  | 21.7 MB  | 151.3 ms  | 200.9 ms  | 34.0 MB  | 6.9×     |
| `fixtures/onpay/courier-ninjavan-thermal.html`           | 1035.4 ms  | 1152.4 ms  | 21.7 MB  | 149.5 ms  | 201.1 ms  | 30.2 MB  | 6.9×     |
| `fixtures/onpay/courier-posmy-a4.html`                   | 503.3 ms   | 616.2 ms   | 14.0 MB  | 77.3 ms   | 124.3 ms  | 30.2 MB  | 6.5×     |
| `fixtures/onpay/courier-posmy-thermal.html`              | 459.2 ms   | 570.4 ms   | 15.1 MB  | 69.3 ms   | 115.7 ms  | 25.7 MB  | 6.6×     |
| `fixtures/onpay/invoice-10pages.html`                    | 1935.2 ms  | 2003.1 ms  | 32.1 MB  | 403.1 ms  | 494.8 ms  | 95.6 MB  | 4.8×     |
| `fixtures/onpay/invoice-long.html`                       | 751.1 ms   | 863.6 ms   | 13.8 MB  | 152.5 ms  | 217.9 ms  | 42.5 MB  | 4.9×     |
| `fixtures/onpay/invoice-manager.html`                    | 155.4 ms   | 272.5 ms   | 10.9 MB  | 36.1 ms   | 83.8 ms   | 21.7 MB  | 4.3×     |
| `fixtures/onpay/invoice-noimg.html`                      | 64.2 ms    | 175.8 ms   | 10.0 MB  | 19.0 ms   | 69.2 ms   | 18.0 MB  | 3.4×     |
| `fixtures/onpay/invoice-rgba.html`                       | 407.6 ms   | 531.2 ms   | 14.1 MB  | 85.4 ms   | 136.7 ms  | 26.0 MB  | 4.8×     |
| `fixtures/onpay/invoice.html`                            | 358.4 ms   | 484.8 ms   | 13.2 MB  | 68.0 ms   | 123.5 ms  | 26.0 MB  | 5.3×     |
| `fixtures/onpay/ticket.html`                             | 88.8 ms    | 202.8 ms   | 11.3 MB  | 18.2 ms   | 64.2 ms   | 21.7 MB  | 4.9×     |
| `fixtures/mylink/invoice-plain.html`                     | 353.5 ms   | 586.4 ms   | 17.5 MB  | 98.7 ms   | 159.3 ms  | 30.1 MB  | 3.6×     |
| `fixtures/mylink/invoice.html`                           | 363.4 ms   | 597.2 ms   | 16.1 MB  | 100.3 ms  | 164.4 ms  | 30.0 MB  | 3.6×     |
| `fixtures/onsend/einvoice-addon.html`                    | 566.8 ms   | 832.7 ms   | 20.6 MB  | 96.7 ms   | 163.1 ms  | 34.0 MB  | 5.9×     |
| `fixtures/onsend/einvoice.html`                          | 609.1 ms   | 837.3 ms   | 21.2 MB  | 104.8 ms  | 168.5 ms  | 34.2 MB  | 5.8×     |
| `fixtures/onsend/invoice-addon.html`                     | 533.6 ms   | 789.5 ms   | 19.4 MB  | 90.5 ms   | 167.1 ms  | 30.2 MB  | 5.9×     |
| `fixtures/onsend/invoice-free.html`                      | 552.6 ms   | 785.7 ms   | 19.6 MB  | 97.4 ms   | 169.5 ms  | 33.7 MB  | 5.7×     |
| `fixtures/onsend/invoice-pending.html`                   | 547.0 ms   | 753.8 ms   | 19.3 MB  | 94.4 ms   | 157.7 ms  | 30.2 MB  | 5.8×     |
| `fixtures/onsend/invoice.html`                           | 559.7 ms   | 813.0 ms   | 18.0 MB  | 95.0 ms   | 158.2 ms  | 33.7 MB  | 5.9×     |
| `fixtures/oncert/certificate-appreciation-portrait.html` | 11210.6 ms | 11311.8 ms | 193.7 MB | 3205.2 ms | 3294.7 ms | 218.0 MB | 3.5×     |
| `fixtures/oncert/certificate-appreciation.html`          | 11195.6 ms | 11368.6 ms | 184.0 MB | 3279.5 ms | 3538.0 ms | 222.0 MB | 3.4×     |
| `fixtures/oncert/certificate-jpeg.html`                  | 1118.5 ms  | 1269.9 ms  | 146.3 MB | 1072.4 ms | 1126.1 ms | 217.7 MB | 1.0×     |
| `fixtures/oncert/certificate-portrait.html`              | 11020.3 ms | 11432.6 ms | 187.8 MB | 2869.2 ms | 2968.0 ms | 250.2 MB | 3.8×     |
| `fixtures/oncert/certificate.html`                       | 11208.0 ms | 11337.6 ms | 188.2 MB | 2958.9 ms | 2996.0 ms | 229.5 MB | 3.8×     |
| `fixtures/oncert/invoice-pending.html`                   | 606.0 ms   | 849.5 ms   | 21.0 MB  | 104.3 ms  | 166.2 ms  | 33.7 MB  | 5.8×     |
| `fixtures/oncert/invoice.html`                           | 609.8 ms   | 842.2 ms   | 18.4 MB  | 105.9 ms  | 169.8 ms  | 34.0 MB  | 5.8×     |

Geometric mean speed-up: **4.5×** over 31 fixtures; slowest fixture 1.0×. Goal: at least 5× on every fixture and on the mean.
