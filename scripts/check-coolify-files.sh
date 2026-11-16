#!/usr/bin/env bash
# Checks that coolify.uat.yaml is coolify.yaml with only the identity provider
# swapped (AURO-62), so a service added for DAE reaches UAT too. Both files are
# read with both env examples, UAT's last, so a value both use resolves the same
# on each side and only a real difference remains.
# Usage: scripts/check-coolify-files.sh
set -euo pipefail

cd "$(dirname "$0")/.."
dir=deploy/compose

# Every difference allowed, and nothing else. A new one needs a plan PR first.
#
# The identity provider's own service, which either file may run alone.
idp_services='["keycloak"]'
# On registry, the identity provider's variables: DAE signs in through Keycloak
# with a secret, UAT through Entra with none.
idp_vars='^(KEYCLOAK_|ENTRA_)|^(AURO_ISSUERS_FILE|AURO_CONSOLE_IDENTITY_CLIENT_ID)$'
# Until AURO-122 gives the gateway the demo tenant's values, DAE runs it and UAT
# must not, because UAT's managed identity is live from the first start.
# AURO-122 drops it.
dae_only_services='["agentgateway"]'

# IMAGE_TAG from the environment beats both env files, and it's a tag no file
# would hard-code, so a tag pinned in one file differs, even one pinned to uat.
config() {
  IMAGE_TAG=check-coolify-files docker compose \
    --env-file "$dir/coolify.env.example" --env-file "$dir/coolify.uat.env.example" \
    -f "$dir/$1" config --format json
}

dae=$(config coolify.yaml)
uat=$(config coolify.uat.yaml)

# One line per difference. Environment values are never printed, only names.
problems=$(jq -nr \
  --argjson dae "$dae" --argjson uat "$uat" \
  --argjson idp "$idp_services" --argjson dae_only "$dae_only_services" \
  --arg idp_vars "$idp_vars" '
  def show: if . == null then "none" else tojson end;
  # A service as both files must agree on it.
  def shared($name):
    if $name == "registry" and .environment then
      .environment |= with_entries(select(.key | test($idp_vars) | not))
    else . end;
  def differ($a; $b): ($a + $b) | keys[] | select($a[.] != $b[.]);

  ($dae.services | keys) as $d | ($uat.services | keys) as $u |
  (($d - $u - $idp - $dae_only)[] | "coolify.uat.yaml lacks \(.), which coolify.yaml runs."),
  (($u - $d - $idp - $dae_only)[] | "coolify.yaml lacks \(.), which coolify.uat.yaml runs."),
  (($u - ($u - $dae_only))[] | "coolify.uat.yaml runs \(.), which stays off UAT until AURO-122 sets it up for the demo tenant."),
  (($d - ($d - $u) - $idp - $dae_only)[] as $name |
    ($dae.services[$name] | shared($name)) as $a |
    ($uat.services[$name] | shared($name)) as $b |
    differ($a; $b) as $key |
    if $key == "environment" then
      [differ($a.environment // {}; $b.environment // {})] as $vars |
      "\($name) differs in environment: \($vars | join(", "))."
    else
      "\($name) differs in \($key): \($a[$key] | show) in coolify.yaml, \($b[$key] | show) in coolify.uat.yaml."
    end),
  (differ($dae | del(.services); $uat | del(.services)) | "The files differ in their top-level \(.).")
')

if [ -n "$problems" ]; then
  echo "$problems" >&2
  echo "Make the two files agree. Only the differences listed at the top of scripts/check-coolify-files.sh are allowed." >&2
  exit 1
fi
echo "coolify.yaml and coolify.uat.yaml differ only in the identity provider, and in agentgateway until AURO-122."
