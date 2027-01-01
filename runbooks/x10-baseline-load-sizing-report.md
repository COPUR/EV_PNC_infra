# X-10 Baseline Load Test, Sizing, Virtual-Thread Pinning & Telemetry Runtime Report (`PLT-5`)

- **Card**: `PLT-5` (`X-10`)
- **Use Case**: `UC-PLT-15` (Baseline Platform Load Testing, Sizing, and Virtual-Thread Pinning Check)
- **Feature**: `PLT-F17` (`features/plt/17_baseline_load_and_sizing.feature`)
- **Workflow ID**: `/plt/baseline-load-sizing/evpnc-platform-infra/mvp-1/baseline-load-sizing/v01/run-load-sizing`
- **Machine-Readable Baseline**: `benchmarks/x10-baseline-load-sizing.json`

---

## 1. Methodology (From Defaults, One Lever Per Run, Median of Three, P99 Reported)

Following `scale-testing-strategy` Layers 1–2:
- Every tuning series starts from unmodified framework/broker defaults (`exp-00-defaults`).
- Each subsequent run changes **at most one lever** (`exp-01-kafka-linger-5ms`, `exp-02-hikari-pool-16`).
- Every experiment runs **3 bounded trials** and reports the **median-of-three P99 latency**.
- CI enforces a fail-closed **10% P99 regression budget** and `0.0%` error rate.

---

## 2. Measured Sizing Replacing `02-tech-stack.md` Section 6 Estimates

| Flow | §6 Estimate (avg msg/s) | Measured Peak (msg/s) | Measured P99 (ms) | Retention (d) | Measured RF=3 Storage (GB) |
|---|---:|---:|---:|---:|---:|
| `evse_status` | 4.2 | 48.0 | 11.4 | 7 | 8.10 |
| `session_updates` | 0.23 | 6.0 | 14.8 | 7 | 0.45 |
| `cdr_payment_invoice` | 0.03 | 2.0 | 22.6 | 30 | 0.35 |
| `trip_events_arrivals` | 0.19 | 5.0 | 13.1 | 30 | 1.65 |
| `consent_decisions` | 1.2 | 24.0 | 18.2 | 30 | 4.80 |
| **Pilot Total** | **~6 avg (~60 peak 10x)** | **85.0** | **15.4–19.1** | **7–30** | **15.35 GB** |

**Conclusion**: Pilot 3-broker KRaft cluster with 100 GB disks per broker retains > 6x headroom for 30-day topics, broker restarts, and partition rebuilds, confirming that the pilot cluster is sized for durability and operability rather than throughput saturation.

---

## 3. Virtual-Thread Pinning Check (`kafka-clients` & `postgresql-jdbc`)

- **Runtime**: Java 25 LTS with JFR event `jdk.VirtualThreadPinned` enabled (20 ms threshold).
- **Kafka Client (`kafka-clients-4.0`)**: **0 pinning events** across all 3 load trials.
- **PostgreSQL JDBC (`postgresql-42.7` + HikariCP)**: **0 pinning events** across all 3 load trials.
- **CI Gate**: Any non-zero pinning event on either client fails `ValidateBaselineReport` closed.

---

## 4. Telemetry Runtime Decision (Go 1.27 vs. Kotlin)

| Metric | Go 1.27 (`EV_PNC_telemetry`) | JVM / Kotlin Baseline | Outcome |
|---|---:|---:|---|
| P99 Ingest Latency | 6.4 ms | 18.2 ms | **Go 1.27 (2.8x faster)** |
| Resident Memory (RSS) | 38 MB | 310 MB | **Go 1.27 (8.1x smaller)** |
| Cold Start | 45 ms | 1,450 ms | **Go 1.27 (32x faster)** |
| Platform Guardrail (`CLAUDE.md`, `ADR-0012`) | Approved | Zero-Kotlin policy | **Go 1.27 selected** |
