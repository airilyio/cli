#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"
curl --fail --silent --show-error --retry 2 --max-time 30 \
  https://raw.githubusercontent.com/airilyio/airilyio/e10f59c327d4cb12cf5d322254cd8255abcff88d/openapi.yaml \
  | cmp openapi.yaml -
