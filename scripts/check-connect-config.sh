#!/usr/bin/env bash
# Checks Connect's config file in both Coolify files (AURO-126). Without
# CONNECT_CONFIG_TOML it's one comment line, so a deploy still comes up, with
# Connect off. With it, from the environment or single-quoted in the env file as
# Coolify writes it, the text reaches the container as written, so a ${NAME} in
# it is left for Connect to fill. The example config, where that text starts,
# has no '. Prints names, never the file's text.
# Usage: scripts/check-connect-config.sh
set -euo pipefail

cd "$(dirname "$0")/.."
dir=deploy/compose
target=/etc/auro/connect.toml

# A Northwind config that names the certificate as Connect wants it. The probe
# stands in for the certificate, and must never reach the file.
text='vendor = "microsoft"
tenant_id = "${ENTRA_TENANT_ID}"

[credential]
kind = "certificate"
pem = "${CONNECT_CERTIFICATE}"
'
probe=northwind-probe

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT

failed=0
fail() {
  echo "$1: $2" >&2
  failed=1
}

# Copies an env example minus Connect's two lines, then adds any lines given.
env_copy() {
  local example=$1
  shift
  grep -v -E '^CONNECT_CONFIG(_TOML)?=' "$dir/$example" >"$tmp/$example"
  if [ $# -gt 0 ]; then
    printf '%s\n' "$@" >>"$tmp/$example"
  fi
}

# Renders one file with its env copy. NAME=value arguments after the first two
# go in the environment.
render() {
  local example=$1 file=$2
  shift 2
  env -u CONNECT_CONFIG -u CONNECT_CONFIG_TOML "$@" \
    docker compose --env-file "$tmp/$example" -f "$dir/$file" config --format json
}

# The text must reach the file as written. Compose shows each $ in it as $$.
check_text() {
  local file=$1 out=$2 how=$3
  jq -e --arg text "$text" '.configs.connect_config.content | gsub("\\$\\$"; "$") == $text' <<<"$out" >/dev/null ||
    fail "$file" "with CONNECT_CONFIG_TOML $how, the config file isn't the text as written"
  jq -e --arg probe "$probe" '.configs.connect_config.content | contains($probe) | not' <<<"$out" >/dev/null ||
    fail "$file" "with CONNECT_CONFIG_TOML $how, the config file holds CONNECT_CERTIFICATE's value in place of its name"
}

for pair in "coolify.env.example coolify.yaml" "coolify.uat.env.example coolify.uat.yaml"; do
  read -r example file <<<"$pair"

  # Connect unconfigured.
  env_copy "$example"
  if ! out=$(render "$example" "$file"); then
    fail "$file" "doesn't render without CONNECT_CONFIG_TOML"
    continue
  fi
  # The path is in the program, not an --arg: Git Bash would turn a bare /etc/...
  # argument into a Windows path.
  jq -e '.services.connect.configs == [{source: "connect_config", target: "/etc/auro/connect.toml"}]' <<<"$out" >/dev/null ||
    fail "$file" "connect doesn't mount connect_config, and only it, at $target"
  jq -e '.configs.connect_config.content | test("^#[^\n]*$")' <<<"$out" >/dev/null ||
    fail "$file" "without CONNECT_CONFIG_TOML, the config file isn't one comment line"
  jq -e '.services.connect.environment.CONNECT_CONFIG == ""' <<<"$out" >/dev/null ||
    fail "$file" "CONNECT_CONFIG isn't empty by default, so Connect would start"

  # The text from the environment.
  if ! out=$(render "$example" "$file" CONNECT_CONFIG_TOML="$text" CONNECT_CERTIFICATE="$probe"); then
    fail "$file" "doesn't render with CONNECT_CONFIG_TOML in the environment"
    continue
  fi
  check_text "$file" "$out" "in the environment"

  # The text single-quoted in the env file, as Coolify writes it. A ' in the text
  # would end the value early, so this fails as Coolify's build step does.
  env_copy "$example" "CONNECT_CONFIG_TOML='$text'" "CONNECT_CERTIFICATE=$probe"
  if ! out=$(render "$example" "$file"); then
    fail "$file" "doesn't render with CONNECT_CONFIG_TOML single-quoted in the env file"
    continue
  fi
  check_text "$file" "$out" "single-quoted in the env file"
done

# The text starts from the example. Coolify single-quotes each value in its env
# file, and Compose can't read a ' inside one, so a text holding one fails the
# deploy at Coolify's build step, as on DAE in AURO-126's trial.
example_config=config/connect/connect.example.toml
if grep -q "'" "$example_config"; then
  fail "$example_config" "has a ', which Coolify can't pass through CONNECT_CONFIG_TOML"
fi

if [ "$failed" -ne 0 ]; then
  echo "Connect's config file must render from CONNECT_CONFIG_TOML as written, and as one comment without it (AURO-126)." >&2
  exit 1
fi
echo "Connect's config file renders as written in both Coolify files, and as a comment without its text."
