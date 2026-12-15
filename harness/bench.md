# Benchmark

Generated 2026-12-15 10:37 by `go run ./harness/cmd/bench -runs 21`. PHP 8.3.37 with OPcache (no JIT), dompdf 3.1.6 unpatched. Warm median of 21 runs; cold is the first render in a fresh process.

| Fixture | PHP warm | PHP cold | PHP peak | Go warm | Go cold | Go peak | Speed-up |
| --- | --- | --- | --- | --- | --- | --- | --- |
| `fixtures/onpay/invoice-noimg.html` | 67.8 ms | 179.6 ms | 9.2 MB | — | — | — | — |
| `fixtures/onpay/invoice.html` | 358.6 ms | 468.7 ms | 12.5 MB | — | — | — | — |
| `fixtures/onpay/ticket.html` | 89.7 ms | 206.2 ms | 11.3 MB | — | — | — | — |

No Go timings yet.
