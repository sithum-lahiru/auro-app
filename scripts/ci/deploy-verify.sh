#!/usr/bin/env bash
# Waits until an environment reports the version just built and its identity
# provider answers, because Coolify's redeploy call returns once the deploy is
# queued. DEPLOY_VERIFY_TIMEOUT sets the wait in seconds.
# Usage: scripts/ci/deploy-verify.sh <public-url> <issuer-url> <version>
set -euo pipefail

usage="usage: scripts/ci/deploy-verify.sh <public-url> <issuer-url> <version>"
public_url="${1:?$usage}"
issuer_url="${2:?$usage}"
version="${3:?$usage}"
timeout="${DEPLOY_VERIFY_TIMEOUT:-600}"

# One JSON field from a URL, or "nothing" while the service can't answer.
field() {
  curl -fsS --max-time 10 "$1" 2>/dev/null | jq -er "$2" 2>/dev/null || echo nothing
}

deadline=$((SECONDS + timeout))
while :; do
  seen_version=$(field "$public_url/healthz" .version)
  seen_issuer=$(field "$issuer_url/.well-known/openid-configuration" .issuer)

  if [ "$seen_version" = "$version" ] && [ "$seen_issuer" = "$issuer_url" ]; then
    echo "$public_url reports $version, and the issuer is $issuer_url."
    exit 0
  fi

  if [ "$SECONDS" -ge "$deadline" ]; then
    break
  fi
  sleep 5
done

echo "Gave up after ${timeout}s. Wanted version $version and saw $seen_version; wanted issuer $issuer_url and saw $seen_issuer." >&2
exit 1
