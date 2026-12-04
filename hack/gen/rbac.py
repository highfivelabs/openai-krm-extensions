#!/usr/bin/env python3
# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
"""Point config/rbac/rbac.yaml's ClusterRole at types.yaml's kinds: their
groups, and their resources with /status and /finalizers. generate.sh runs
it after the generator, so a kind added or removed is in the role too."""
import os
import sys

import yaml

root = sys.argv[1] if len(sys.argv) > 1 else os.path.abspath(os.path.join(os.path.dirname(__file__), "..", ".."))
path = os.path.join(root, "config", "rbac", "rbac.yaml")
src = open(path).read()
header = "".join(ln for ln in src.splitlines(True) if ln.startswith("#"))
docs = list(yaml.safe_load_all(src))
kinds = yaml.safe_load(open(os.path.join(root, "types.yaml")))["kinds"]
groups = sorted({k["group"] for k in kinds})
plurals = sorted({k["plural"] for k in kinds})
role = next(d for d in docs if d["kind"] == "ClusterRole")
for rule, suffix in zip(role["rules"][:3], ("", "/status", "/finalizers")):
    rule["apiGroups"] = list(groups)
    rule["resources"] = [p + suffix for p in plurals]
with open(path, "w") as f:
    f.write(header)
    yaml.safe_dump_all(docs, f, sort_keys=False)
