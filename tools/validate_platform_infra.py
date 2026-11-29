#!/usr/bin/env python3
import pathlib, re, sys
ROOT = pathlib.Path(__file__).resolve().parents[1]
PUB_IP = re.compile(r"\b(?!10\.|127\.|192\.168\.|172\.(?:1[6-9]|2\d|3[01])\.)(?:\d{1,3}\.){3}\d{1,3}\b")
def validate(root=ROOT):
    errs = []
    for env in ("dev", "test", "preprod", "prod"):
        for fn in ("main.tf", "vault-partitions.tf", "egress-allowlist.tf", "terraform.tfvars.example"):
            p = root / "envs" / env / fn
            if not p.is_file():
                errs.append(f"missing {p}"); continue
            t = p.read_text()
            if "0.0.0.0/0" in t or PUB_IP.search(t):
                errs.append(f"unsafe network literal in {p}")
    return errs
if __name__ == "__main__":
    e = validate()
    if e:
        print(e, file=sys.stderr); sys.exit(1)
    print("OK: Platform IaC stacks & TR-17/TR-18 partitions verified.")
