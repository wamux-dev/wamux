#!/usr/bin/env bash
# Publish @wamux/sdk with the version stamped from the repo VERSION file
# (single source of truth). Manual step after a release:
#   1. authenticate with the npm registry (bun publish reads ~/.npmrc;
#      `bun pm whoami` verifies the active account)
#   2. ./scripts/publish-sdk.sh
set -euo pipefail

cd "$(dirname "$0")/../sdk/typescript"
V="$(tr -d '[:space:]' < ../../VERSION)"
B="$(command -v bun)"
echo "Publishing @wamux/sdk@$V"
"$B" pm pkg set version="$V"
"$B" run check:types
"$B" run build
"$B" publish --access public
