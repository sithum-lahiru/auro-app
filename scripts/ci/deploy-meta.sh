#!/usr/bin/env bash
# Decides whether a ref may deploy to an environment, and names the build
# (ADR-003). DAE takes develop, and everything beyond DAE takes a frozen branch.
# Prints sha12= and version= lines, or refuses.
# Usage: scripts/ci/deploy-meta.sh <environment> <ref> <sha>
set -euo pipefail

usage="usage: scripts/ci/deploy-meta.sh <environment> <ref> <sha>"
environment="${1:?$usage}"
ref="${2:?$usage}"
sha="${3:?$usage}"
sha12="${sha:0:12}"

case "$environment" in
  dae)
    if [ "$ref" != develop ]; then
      echo "dae deploys only from develop, not $ref (ADR-003)." >&2
      exit 1
    fi
    version="0.0.0-develop.$sha12"
    ;;
  *)
    if [[ ! "$ref" =~ ^(release|hotfix)-([0-9]+\.[0-9]+\.[0-9]+)$ ]]; then
      echo "$environment deploys only from a frozen release-X.Y.Z or hotfix-X.Y.Z branch, not $ref (ADR-003)." >&2
      exit 1
    fi
    version="${BASH_REMATCH[2]}"
    ;;
esac

echo "sha12=$sha12"
echo "version=$version"
