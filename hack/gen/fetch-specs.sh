#!/usr/bin/env bash
# Copyright 2026 High Five Labs
# SPDX-License-Identifier: Apache-2.0
# Download the vendor's OpenAPI specs at the commits vendor.yaml pins.
set -euo pipefail
cd "$(dirname "$0")"
mkdir -p specs
[ -s specs/openai.json ] || curl -fsSL -o specs/openai.json "https://raw.githubusercontent.com/openai/openai-openapi/1a1d437d8e09bf03745c089cb5981d1686a18c9e/openapi.json"
