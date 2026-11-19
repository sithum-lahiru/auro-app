#!/usr/bin/env bash
# Resets UAT to the demo's starting state (AURO-62). It rebuilds UAT's auro
# database from the migrations and the Northwind seed, with UAT's settings, and
# leaves the logins, the evidence volume and the server's marker alone.
# docs/DEPLOYMENT.md's "Resetting UAT" is the runbook.
#
# Run it from a laptop, on a checkout of the frozen branch UAT runs, as a person
# whose user on the VM can run docker. Every remote command goes through UAT_SSH,
# which defaults to `ssh -T <ssh-host>` and is split on spaces, so tests can put a
# stub in its place. Every SQL goes on standard input, so the values file's
# settings are on no command line, here or on the VM.
#
# Usage: scripts/uat-reset.sh <ssh-host> <postgres-container> <compose-project>
set -euo pipefail

die() {
  printf 'uat-reset: %s\n' "$*" >&2
  exit 1
}

if [ $# -ne 3 ]; then
  echo "usage: scripts/uat-reset.sh <ssh-host> <postgres-container> <compose-project>" >&2
  exit 2
fi
host=$1 postgres=$2 project=$3

# Both names go into command lines that a shell on the VM reads, so each must be
# a name by Docker's rule and nothing more.
name='^[A-Za-z0-9][A-Za-z0-9_.-]*$'
[[ $postgres =~ $name ]] || die "$postgres isn't a container name"
[[ $project =~ $name ]] || die "$project isn't a compose project name"

# The repo is found from the script rather than from git, so the paths below
# hold whatever directory it's run from.
cd "$(dirname "${BASH_SOURCE[0]}")/.."

if [ -n "${UAT_SSH:-}" ]; then
  read -r -a ssh_cmd <<<"$UAT_SSH"
else
  ssh_cmd=(ssh -T "$host")
fi

# on_vm runs one command line on the VM, with nothing on its standard input.
on_vm() { "${ssh_cmd[@]}" "$1" </dev/null; }

# server_psql runs psql as postgres in the server's container, on database $1
# with any further flags, reading SQL from standard input. The first error stops it.
server_psql() {
  "${ssh_cmd[@]}" "docker exec -i $postgres psql -X -q -v ON_ERROR_STOP=1 -U postgres -d $1 ${*:2}"
}

# 1. The guard. UAT's server is marked once, on its postgres database, which the
# reset never drops, so a reset that stopped halfway still passes it.
echo "==> checking that $postgres is UAT's server"
marker=$(server_psql postgres -t -A <<<"SELECT current_setting('auro.environment', true);") ||
  die "couldn't read auro.environment from the postgres database in $postgres. Nothing was changed"
if [ "$marker" != uat ]; then
  found=${marker:+set to $marker}
  die "the postgres database in $postgres has auro.environment ${found:-unset}, not uat, so it isn't UAT's server. Nothing was changed"
fi

# 2. The prompt. Only uat goes on.
printf "This stops %s on %s and drops every row in UAT's auro database.\nType uat to go on: " "$project" "$host" >&2
answer=''
read -r answer || true
[ "$answer" = uat ] || die "not confirmed. Nothing was changed"

# 3. The values file. It holds the demo tenant's ID, its people's object IDs and
# its agents' client IDs, which never go in the repo, so it lives outside it and
# only its owner may use it.
values=$HOME/.config/auro/uat-seed.env
[ -f "$values" ] || die "there's no $values. Create it as docs/DEPLOYMENT.md's Resetting UAT says. Nothing was changed"
# Characters 5 to 10 of ls's mode are the group's and others' permissions. ls
# reads the same on Linux and macOS, where stat doesn't, and the name is ours.
# shellcheck disable=SC2012
access=$(ls -ln -- "$values" | cut -c5-10)
[ "$access" = ------ ] || die "others can use $values. Run chmod 600 on it. Nothing was changed"

issuer='' tenant='' people='' labels='' intake_agent='' applicant_helper=''
n=0
while IFS= read -r line || [ -n "$line" ]; do
  n=$((n + 1))
  line=${line%$'\r'}
  case $line in
    '' | '#'*) ;;
    AURO_SEED_ISSUER=*) issuer=${line#*=} ;;
    AURO_SEED_MICROSOFT_TENANT=*) tenant=${line#*=} ;;
    AURO_SEED_MICROSOFT_PEOPLE=*) people=${line#*=} ;;
    AURO_SEED_MICROSOFT_LABELS=*) labels=${line#*=} ;;
    AURO_SEED_INTAKE_AGENT_CLIENT_ID=*) intake_agent=${line#*=} ;;
    AURO_SEED_APPLICANT_HELPER_CLIENT_ID=*) applicant_helper=${line#*=} ;;
    # The line may hold a value, so only its number is shown.
    *) die "line $n of $values isn't one of the reset's settings. Nothing was changed" ;;
  esac
done <"$values"
missing=''
[ -n "$issuer" ] || missing+=' AURO_SEED_ISSUER'
[ -n "$tenant" ] || missing+=' AURO_SEED_MICROSOFT_TENANT'
[ -n "$people" ] || missing+=' AURO_SEED_MICROSOFT_PEOPLE'
[ -n "$labels" ] || missing+=' AURO_SEED_MICROSOFT_LABELS'
[ -z "$missing" ] || die "$values doesn't set$missing. Nothing was changed"
# A quoted value would reach the seed with its quotes.
[[ $issuer == https://* ]] || die "AURO_SEED_ISSUER in $values isn't an https URL. Write it with no quotes. Nothing was changed"

# The two agents' Entra client IDs (AURO-122), both or neither. Without them the
# seed names the agents by its own subjects, and their Entra tokens are refused.
# With one alone, one agent would be seeded right and one wrong, which is harder
# to see than neither, so that's refused. Each must be a lower-case GUID, as
# Entra's azp is, because the seed's subject has to match it exactly. A value is
# never shown, only the setting's name.
guid='^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$'
if [ -n "$intake_agent" ] && [ -z "$applicant_helper" ]; then
  die "$values sets AURO_SEED_INTAKE_AGENT_CLIENT_ID but not AURO_SEED_APPLICANT_HELPER_CLIENT_ID. Set both or neither. Nothing was changed"
elif [ -z "$intake_agent" ] && [ -n "$applicant_helper" ]; then
  die "$values sets AURO_SEED_APPLICANT_HELPER_CLIENT_ID but not AURO_SEED_INTAKE_AGENT_CLIENT_ID. Set both or neither. Nothing was changed"
elif [ -n "$intake_agent" ]; then
  [[ $intake_agent =~ $guid ]] ||
    die "AURO_SEED_INTAKE_AGENT_CLIENT_ID in $values isn't a lower-case GUID. Write it as Entra shows it, with no quotes. Nothing was changed"
  [[ $applicant_helper =~ $guid ]] ||
    die "AURO_SEED_APPLICANT_HELPER_CLIENT_ID in $values isn't a lower-case GUID. Write it as Entra shows it, with no quotes. Nothing was changed"
  # The seed gives both agents the same issuer, so one ID in both would break its
  # unique key, after step 5 has dropped the database.
  [ "$intake_agent" != "$applicant_helper" ] ||
    die "AURO_SEED_INTAKE_AGENT_CLIENT_ID and AURO_SEED_APPLICANT_HELPER_CLIENT_ID in $values are the same. Each is its own app's client ID. Nothing was changed"
else
  echo "uat-reset: $values sets neither AURO_SEED_INTAKE_AGENT_CLIENT_ID nor AURO_SEED_APPLICANT_HELPER_CLIENT_ID, so the seed names the agents intake-agent and applicant-helper, and their Entra tokens will be refused as unknown_principal." >&2
fi

# Another resource's UUID would have step 4 stop its containers, and step 5 drop
# the database, before step 6 finds no migrate. So a project with containers but
# no migrate is refused here. An empty one, such as a mistyped UUID, goes on, and
# stops at step 6 after the drop, which a rerun with the right UUID repairs.
label="label=com.docker.compose.project=$project"
in_project=$(on_vm "docker ps -aq --filter $label") ||
  die "couldn't list $project's containers. Nothing was changed"
if [ -n "$in_project" ]; then
  has_migrate=$(on_vm "docker ps -aq --filter $label --filter label=com.docker.compose.service=migrate") ||
    die "couldn't list $project's containers. Nothing was changed"
  [ -n "$has_migrate" ] || die "$project has containers but no migrate, so it isn't the auro-uat resource's UUID. Nothing was changed"
fi

# From here on the server changes, so a failure says how to recover.
partway() {
  [ $? -eq 0 ] || echo "uat-reset: stopped partway. Run it again: the guard still passes, and it starts over." >&2
}
trap partway EXIT

# 4. Stop the compose project's containers, found by the label Compose gives
# them. Postgres is a separate resource, so it keeps running, and stopping a
# container keeps its volumes, the evidence packs' among them.
echo "==> stopping $project"
running=$(on_vm "docker ps -q --filter $label")
if [ -n "$running" ]; then
  on_vm "docker stop ${running//$'\n'/ }" >/dev/null
else
  echo "nothing in $project was running"
fi

# 5. Drop and rebuild the database. The logins survive, because roles belong to
# the server.
echo "==> dropping and creating auro"
server_psql postgres <<'SQL'
SET client_min_messages = warning;
DROP DATABASE IF EXISTS auro WITH (FORCE);
CREATE DATABASE auro;
SQL
echo "==> bootstrap"
server_psql auro <internal/db/bootstrap.sql

# 6. migrate first, as the compose file's depends_on has it.
echo "==> migrate"
migrate=$(on_vm "docker ps -aq --filter $label --filter label=com.docker.compose.service=migrate")
case $migrate in
  '') die "$project has no migrate container. It should be the auro-uat resource's UUID" ;;
  *$'\n'*) die "$project has more than one migrate container" ;;
esac
code=$(on_vm "docker start $migrate >/dev/null && docker wait $migrate")
[ "$code" = 0 ] || die "migrate exited ${code:-without a code}. Its log is on auro-uat's page in Coolify"

# 7. The seed, as docs/DEPLOYMENT.md step 10 runs it, with UAT's settings. It
# goes in before the rest start, because the Authorizer reports healthy only once
# it holds rules, and the rules come from the seed. It needs only Postgres.
# printf is a builtin, so the values are in no process's arguments.
quote() { printf "'%s'" "${1//\'/\'\'}"; }
seed_sql() {
  printf 'SET auro.seed_issuer = %s;\n' "$(quote "$issuer")"
  printf 'SET auro.seed_microsoft_tenant = %s;\n' "$(quote "$tenant")"
  printf 'SET auro.seed_microsoft_people = %s;\n' "$(quote "$people")"
  printf 'SET auro.seed_microsoft_labels = %s;\n' "$(quote "$labels")"
  if [ -n "$intake_agent" ]; then
    printf 'SET auro.seed_intake_agent_client_id = %s;\n' "$(quote "$intake_agent")"
    printf 'SET auro.seed_applicant_helper_client_id = %s;\n' "$(quote "$applicant_helper")"
  fi
  printf 'SET ROLE auro_migrate;\nBEGIN;\n'
  cat demo/northwind/seed.sql
  printf 'COMMIT;\n'
}
# An error can quote the value it failed on, and the tenant's and people's IDs
# are GUIDs, so every GUID psql prints is masked.
mask() { sed -E 's/[[:xdigit:]]{8}(-[[:xdigit:]]{4}){3}-[[:xdigit:]]{12}/<guid>/g'; }
echo "==> seed"
if ! out=$(seed_sql | server_psql auro 2>&1); then
  printf '%s\n' "$out" | mask >&2
  die "the seed failed, and rolled back"
fi
[ -z "$out" ] || printf '%s\n' "$out" | mask

# 8. The rest of the services, once their data is there.
echo "==> starting the rest"
all=$(on_vm "docker ps -aq --filter $label")
others=$(grep -vxF -- "$migrate" <<<"$all" || true)
[ -n "$others" ] || die "$project has nothing to start besides migrate"
others=${others//$'\n'/ }
on_vm "docker start $others" >/dev/null

# A service with no health check counts once it's running.
echo "==> waiting for each service to report healthy"
format='{{.Name}} {{if .State.Health}}{{.State.Health.Status}}{{else}}{{.State.Status}}{{end}}'
deadline=$((SECONDS + 180))
while :; do
  states=$(on_vm "docker inspect --format '$format' $others")
  waiting=$(grep -Ev ' (healthy|running)$' <<<"$states" || true)
  [ -n "$waiting" ] || break
  [ "$SECONDS" -lt "$deadline" ] || die "not healthy after 3 minutes: ${waiting//$'\n'/, }"
  sleep 5
done

# 9. The row count of each table the seed writes. The tables come from the
# seed's own INSERTs, so a table a later ticket seeds is counted too.
count_sql() {
  local table union=''
  while read -r table; do
    printf "%sSELECT '%s' AS \"table\", count(*) AS rows FROM %s\n" "$union" "${table//\"/}" "$table"
    union='UNION ALL '
  done < <(sed -nE 's/^INSERT INTO ([a-z_]+\.("[a-z_]+"|[a-z_]+)).*/\1/p' demo/northwind/seed.sql | sort -u)
  echo 'ORDER BY 1;'
}
echo "==> rows per table"
count_sql | server_psql auro

echo "UAT is reset."
