# ADR-0009: Strimzi, Apache Kafka 4.x, Client, and Spring Modulith Compatibility Matrix

- **Status:** Accepted
- **Date:** 2026-12-24
- **Trace:** `UC-PLT-11` / `PLT-FS-06` / `PLT-F13` (`PLT-1`)

## Pinned Compatible Versions
| Component | Pinned Version | Notes |
|---|---|---|
| Strimzi Cluster Operator | `0.45.0` | Supports Kafka 4.0.x KRaft-only node pools (`KafkaNodePool`) |
| Apache Kafka | `4.0.0` (`metadataVersion: 4.0-IV3`) | KRaft-only (ZooKeeper removed), KIP-848 GA |
| `org.apache.kafka:kafka-clients` | `4.0.0` | Native KIP-848 `group.protocol=consumer` |
| Spring Modulith | `2.0.0` | Compatible with Spring Boot 4.0.x and Java 25 LTS |
| Java Runtime | `25` (LTS) | Mandatory platform baseline (never Java 26) |

## KIP-848 Consumer Protocol & Static Membership
- Brokers enable `group.coordinator.rebalance.protocols: classic,consumer`.
- Services use `group.protocol=consumer` (KIP-848 server-side cooperative rebalancing) with static membership (`group.instance.id=${POD_NAME}`) to eliminate stop-the-world rebalances during rolling restarts and single-broker failover drills.
- Fallback rationale: legacy clients that do not yet support KIP-848 may use `classic` protocol only with an explicit exception recorded on the service ADR.
