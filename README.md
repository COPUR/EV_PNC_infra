# EV_PNC_infra

Environments, cluster wiring, key vault partitions, static egress IPs and hub allow-lists, runbooks for the EV_PNC_ platform. Private: topology and allow-lists are not public.

Part of the **EV_PNC** platform: a neutral eMSP integration layer for Turkey-first, Europe-ready Plug&Charge, navigation and payments. The platform is neither a CPO nor a payment institution.

> Plug in, charging starts, payment completes in the background.

## Scope

- dev, test, preprod, prod stacks built from EV_PNC_infra-modules
- Static egress IPs and Hubject QA/PROD allow-lists (TR-17); separate CSRs per environment
- Key vault / HSM partitions for hub mTLS keys, OAuth secrets and PSP secrets (TR-18); consent gets its own partition
- Argo CD applications, observability stack, SLO rules for platform services
- Runbooks and on-call policy

## Tech stack

Terraform, Helm, Argo CD, Prometheus, Grafana

## Packaging

- Published components: (no published component)
- Depends on: nothing outside this repo
- Depended on by: no repo
- Dependency rules: no cycles (ADP); depend towards more stable components (SDP); published `*-api` components hold abstractions, deployables hold concrete code (SAP). CI runs `tools/packaging_check.py --strict` from `EV_PNC_docs`.
- Owner: DevOps agent · Wave 1 (now, before the 2026-12-07 gate) · Visibility: private

## Proposed layout

```
envs/{dev,test,preprod,prod}
argocd/
runbooks/
```

## Related

- Plan: `repo-plan/v2/README.md` (project files); consent repos: `EV_PnC_Consent_*` (`repo-plan/consent/README.md`)
- Docs: [EV_PNC_docs](https://github.com/COPUR/EV_PNC_docs)

## Status

Scaffold only. Not production ready.

## License

None (private)
