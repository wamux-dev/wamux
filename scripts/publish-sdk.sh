#!/usr/bin/env bash
# Publish @wamux/sdk with the version stamped from the repo VERSION file
# (single source of truth). Manual step after a release:
#   1. npm login (account owning the @wamux scope)
#   2. ./scripts/publish-sdk.sh
set -euo pipefail

cd "$(dirname "$0")/../sdk/typescript"
V="$(tr -d '[:space:]' < ../../VERSION)"
echo "Publishing @wamux/sdk@$V"
npm version "$V" --no-git-tag-version
npm run check:types
npm run build
npm publish --access public
