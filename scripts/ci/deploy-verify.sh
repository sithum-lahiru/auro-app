#!/usr/bin/env bash
# Waits until an environment reports the version just built and its identity
# provider answers, because Coolify's redeploy call returns once the deploy is
# queued. DEPLOY_VERIFY_TIMEOUT sets the wait in seconds.
#
# It never prints an issuer. On UAT the issuer URL holds the demo tenant's ID,
# and deploy.yml copies this output into the run's job summary, so it says only
# whether the issuer answered as ISSUER_URL.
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
    echo "$public_url reports $version, and the issuer answers as ISSUER_URL."
    exit 0
  fi

  if [ "$SECONDS" -ge "$deadline" ]; then
    break
  fi
  sleep 5
done

if [ "$seen_issuer" = "$issuer_url" ]; then
  issuer="answered as ISSUER_URL"
elif [ "$seen_issuer" = nothing ]; then
  issuer="didn't answer at ISSUER_URL"
else
  issuer="answered at ISSUER_URL as another issuer"
fi
echo "Gave up after ${timeout}s. Wanted version $version and saw $seen_version; the issuer $issuer." >&2
exit 1
