---
description: "Corvus benchmark on 2 vCPU: requests per second, latency and memory for plain proxying, security rules, HTTPS, the access queue and challenges."
---

# Performance

Measured with the [benchmark workflow](https://github.com/corvus-gateway/corvus/blob/main/docs/benchmark.md)
on a GitHub-hosted `ubuntu-24.04` runner (4 vCPU AMD EPYC 9V45): Corvus pinned to **2 vCPU**, the
load generator and the backend on the other two, 64 keep-alive connections, `GET /` with a 3-byte
response.

| Scenario | req/s | p50 | p99 | Memory |
|---|---:|---:|---:|---:|
| nginx 1.28 reverse proxy (baseline) | 107,688 | 0.58 ms | 1.04 ms | 18 MB |
| Corvus, default host | 79,370 | 0.76 ms | 1.98 ms | 77 MB |
| Corvus, 30 rules + 1,000-CIDR list + exploit blocking + headers + rate limit | 55,304 | 1.09 ms | 2.93 ms | 81 MB |
| Corvus, HTTPS (ECDSA P-256), keep-alive | 63,506 | 0.95 ms | 2.19 ms | 85 MB |
| Corvus, HTTPS, new TLS handshake per request | 4,847 handshakes/s | 5.32 ms | 10.35 ms | 93 MB |
| Corvus, access queue (admitted visitors) | 56,695 | 1.09 ms | 2.17 ms | 90 MB |
| Corvus, challenge rule (visitors with a pass) | 59,174 | 1.03 ms | 2.39 ms | 89 MB |

Corvus reaches about three quarters of plain nginx's throughput; the full protection set costs about
30 % on top of that. The runner is shared and the responses are tiny, so the numbers are meant for
comparing scenarios and versions, not as capacity guarantees. Memory includes the control plane and
the built-in access-queue store.
