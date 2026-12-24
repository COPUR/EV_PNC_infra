# ADR-0012: Spring Boot 4.x Pinning and OSS Support Window

- **Status:** Accepted
- **Date:** 2026-12-24
- **Trace:** `UC-PLT-11` / `PLT-FS-06` / `PLT-F13` (`PLT-1`)

## Decision
Pin **Spring Boot `4.0.x`** (on **Java 25 LTS**) across `infra-modules` and all platform Spring services.

## OSS Support Window Confirmation
- Spring Boot `4.0.x` GA (November 2025) provides a **12-month OSS support window** (through November 2026) followed by `4.1.x` (May 2026 – May 2027) and `4.2.x` (November 2026 – November 2027) on the standard Spring Boot minor-release cadence.
- Services track the active `4.x` OSS minor line via automated shift-left dependency checks (`osv-scanner`, `trivy`) so no service runs on an EOL Spring Boot line.
- Java version is pinned to **Java 25 LTS** (never Java 26).
