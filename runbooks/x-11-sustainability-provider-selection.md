# Sustainability Proxy Metrics, Non-Prod Scale-to-Zero & Provider Energy Selection (`X-11` / `PLT-6`)

- **Card**: `PLT-6` (`X-11`)
- **Use Case**: `UC-PLT-16` (Sustainability Proxy Metrics and Non-Production Scale-to-Zero)
- **Feature**: `PLT-F18` (`features/plt/18_sustainability_scale_to_zero.feature`)
- **Workflow ID**: `/plt/sustainability-metrics/evpnc-platform-infra/mvp-1/nonprod-scale-to-zero/v01/scale-nonprod-to-zero`
- **Owner Role**: `devops-agent` (`PLT Platform` squad), approved by `product-owner`

---

## 1. Per-Service Sustainability Proxy Metrics Dashboard

Dashboard `evpnc-x11-sustainability-per-service` (`observability/x-11-sustainability-scale-to-zero.json` + `observability/x-11-prometheus-sustainability-rules.yaml`) tracks two business-normalized proxy metrics per service (`ocpi-emsp`, `hub-gateway`, `payments`, `invoicing`, `planner`, `telemetry`, `consent-decision`):

1. **CPU-seconds per 1,000 sessions**: `evpnc:service_cpu_seconds_per_1k_sessions:rate24h`
2. **GB stored per 1,000 sessions**: `evpnc:service_gb_stored_per_1k_sessions:avg24h`

---

## 2. Preproduction & Non-Production Idle-to-Zero Job

- Non-production environments (`dev`, `test`, `preprod`) run an automated scale-to-zero CronJob (`preprod-idle-scale-to-zero`) that scales stateless deployments and workers to **`0` replicas** outside weekday test windows (`08:00–20:00 UTC+3`, Monday–Friday), unless an explicit `test_window_override` lease is active for a nightly load/volume run.
- Production (`prod`) has `scale_to_zero_enabled: false` and maintains high-availability replicas (`>= 3`) across dual Türkiye regions (`ADR-0020`).

---

## 3. Provider Energy Data at Provider Selection (`SUS01-BP01`)

Aligned with AWS Well-Architected Sustainability Pillar **`SUS01-BP01`** (*Choose region based on both business requirements and sustainability goals*), every cloud/managed Kubernetes hosting RFP and region selection evaluation (`P1-02` / `ADR-0020`) MUST request and score four mandatory provider energy disclosures before contract award:

1. **`annual_pue`**: Verified trailing-12-month facility Power Usage Effectiveness (PUE).
2. **`renewable_energy_share_pct`**: Percentage of data-center electricity matched by renewable energy / I-REC / PPA certificates.
3. **`grid_carbon_intensity_gco2e_per_kwh`**: Regional grid carbon intensity in `gCO2e/kWh` for primary and DR regions.
4. **`scope2_and_scope3_customer_emissions_report`**: Automated customer carbon-footprint API or monthly Scope 2 (market/location-based) and Scope 3 embodied hardware emissions reporting.
