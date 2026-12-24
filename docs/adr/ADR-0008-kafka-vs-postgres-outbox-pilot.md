# ADR-0008: Kafka vs Postgres-Outbox Pilot Decision

- **Status:** Accepted
- **Date:** 2026-12-24
- **Trace:** `UC-PLT-11` / `PLT-FS-06` / `PLT-F13` (`PLT-1`)

## Context
Banking and EV services require reliable cross-domain event delivery without distributed XA/2PC transactions.

## Decision
Adopt **Transactional Outbox in PostgreSQL** inside each BIAN Service Domain combined with **Apache Kafka 4.x KRaft** as the cross-domain event bus:
- Each Service Domain owns its Control Record and schema; `@Transactional` stays strictly within one domain.
- Domain state change and outbox row (plus idempotency key) are committed atomically in the same local Postgres transaction (`READ_COMMITTED`, `@Version` or `PESSIMISTIC_WRITE` for ledger/balance mutations).
- An outbox relay publishes committed events to Kafka 4.x (`acks=all`, `enable.idempotence=true`); no synchronous cross-domain calls occur inside a transaction.
- Audit logging uses `REQUIRES_NEW`; inquiries use `@Transactional(readOnly = true)`.
- **Pilot decision:** Postgres-outbox alone is insufficient for multi-consumer fan-out and replay across families; Kafka 4.x KRaft provides durable log replay while Postgres-outbox guarantees local transactional atomicity.
