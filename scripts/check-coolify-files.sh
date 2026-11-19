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
# On agentgateway, the token check's values: DAE trusts Keycloak and waits for
# it, UAT trusts Entra (AURO-122).
gateway_idp_vars='^AGENTGATEWAY_(JWT_[A-Z_]+|JWKS_URL|[A-Z]+_CLAIM)$'
# DAE's gateway reaches Azure with a service principal's secret. UAT's uses its
# managed identity, so a secret there is refused, not allowed.
dae_only_gateway_vars='["AZURE_CLIENT_SECRET"]'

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
  --argjson idp "$idp_services" --argjson dae_only_gateway "$dae_only_gateway_vars" \
  --arg idp_vars "$idp_vars" --arg gateway_idp_vars "$gateway_idp_vars" '
  def show: if . == null then "none" else tojson end;
  # A service as both files must agree on it.
  def shared($name):
    if $name == "registry" and .environment then
      .environment |= with_entries(select(.key | test($idp_vars) | not))
    elif $name == "agentgateway" then
      (if .environment then
        .environment |= with_entries(select((.key | test($gateway_idp_vars)) or (.key | IN($dae_only_gateway[])) | not))
      else . end) |
      # DAE waits for Keycloak. Dropping only that entry would leave an empty
      # depends_on against none, so the whole key goes when it is the only one.
      (if (.depends_on // {} | keys) == ["keycloak"] then del(.depends_on) else . end)
    else . end;
  def differ($a; $b): ($a + $b) | keys[] | select($a[.] != $b[.]);

  ($dae.services | keys) as $d | ($uat.services | keys) as $u |
  (($d - $u - $idp)[] | "coolify.uat.yaml lacks \(.), which coolify.yaml runs."),
  (($u - $d - $idp)[] | "coolify.yaml lacks \(.), which coolify.uat.yaml runs."),
  (($uat.services.agentgateway.environment // {} | keys) as $k | ($k - ($k - $dae_only_gateway))[] |
    "coolify.uat.yaml gives agentgateway \(.), which only coolify.yaml may hold: the gateway on UAT reaches Azure as its managed identity."),
  (($d - ($d - $u) - $idp)[] as $name |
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
echo "coolify.yaml and coolify.uat.yaml differ only in the identity provider."
