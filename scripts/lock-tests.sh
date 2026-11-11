#!/usr/bin/env bash
# Records the hashes of a change's acceptance tests in tests.lock (ADR-008).
# A first run locks every file. A later run keeps every line and adds one per new
# file, and it changes or drops a line only for a file it names, after an amendment
# says so. It writes nothing unless the whole run succeeds.
# Usage: scripts/lock-tests.sh <change-name> [<file>...]
#   <file> is a path as tests.lock lists it. It's rehashed, or its line is dropped
#   if it's gone.
set -euo pipefail

change="${1:?usage: scripts/lock-tests.sh <change-name> [<file>...]}"
shift
dir="tests/acceptance/$change"
lock="openspec/changes/$change/tests.lock"

[ -d "openspec/changes/$change" ] || {
  echo "No change folder openspec/changes/$change." >&2
  exit 1
}

if command -v sha256sum >/dev/null; then
  hash=(sha256sum)
else
  hash=(shasum -a 256)
fi

# Git lists the files, not find, so an ignored file such as __pycache__/ is never
# locked. --cached still lists a file deleted with a plain rm, so skip anything
# that isn't on disk: a deleted file is gone, however it went.
files=$(git -c core.quotePath=false ls-files --cached --others --exclude-standard -- "$dir/" |
  LC_ALL=C sort -u | while IFS= read -r file; do
    if [ -f "$file" ]; then echo "$file"; fi
  done)

# has <list> <line>: whether a newline-separated list holds that exact line.
has() { printf '%s\n' "$1" | grep -qxF -- "$2"; }

tmp=$(mktemp "$lock.XXXXXX")
trap 'rm -f "$tmp"' EXIT

if [ ! -f "$lock" ]; then
  if [ $# -gt 0 ]; then
    echo "Nothing is locked yet for $change, so there's no file to replace or drop. Run it with only the change name." >&2
    exit 1
  fi
  if [ -z "$files" ]; then
    echo "No tests found in $dir." >&2
    exit 1
  fi
  while IFS= read -r file; do "${hash[@]}" "$file"; done <<<"$files" >"$tmp"
  chmod 644 "$tmp"
  mv "$tmp" "$lock"
  n=$(wc -l <"$lock" | tr -d ' ')
  echo "Locked $n files in $lock: $n added, 0 replaced, 0 dropped."
  exit 0
fi

# A line is "<sha256>  <path>", or "<sha256> *<path>" from shasum's binary mode.
locked=$(sed 's/^[^ ]* [ *]//' "$lock")
named=""
problems=""
for file in "$@"; do
  has "$locked" "$file" || problems+="$file isn't in $lock, so there's nothing to replace or drop."$'\n'
  named+="$file"$'\n'
done

added=0
replaced=0
dropped=0
tab=$(printf '\t')

# Every locked line stays as it was, unless the run names its file. Each line goes
# out as "<path><tab><line>", so the lock can be sorted by path below.
while IFS= read -r line || [ -n "$line" ]; do
  [ -n "$line" ] || continue
  file=${line#* }
  file=${file#[ *]}
  if has "$files" "$file"; then
    now=$("${hash[@]}" "$file")
    if [ "${now%% *}" = "${line%% *}" ]; then
      echo "$file$tab$line"
    elif has "$named" "$file"; then
      echo "$file$tab$now"
      replaced=$((replaced + 1))
    else
      problems+="$file changed, but it's locked. Name it to replace it, once an amendment says so (ADR-008)."$'\n'
    fi
  elif has "$named" "$file"; then
    dropped=$((dropped + 1))
  else
    problems+="$file is gone, but it's locked. Name it to drop its line, once an amendment says so (ADR-008)."$'\n'
  fi
done <"$lock" >>"$tmp"

# A file the lock doesn't list yet gets a new line.
while IFS= read -r file; do
  if [ -n "$file" ] && ! has "$locked" "$file"; then
    now=$("${hash[@]}" "$file")
    echo "$file$tab$now"
    added=$((added + 1))
  fi
done <<<"$files" >>"$tmp"

# An empty lock passes some sha256sum builds and fails others, CI's among them.
# A line with a problem isn't written either, so check only when there's none.
if [ -z "$problems" ] && [ ! -s "$tmp" ]; then
  problems+="That would drop every line of $lock. A T2 change keeps at least one locked test, so amend the plan instead."$'\n'
fi

if [ -n "$problems" ]; then
  printf '%s' "$problems" >&2
  echo "$lock is unchanged." >&2
  exit 1
fi

sorted=$(LC_ALL=C sort -t "$tab" -k 1,1 "$tmp" | cut -f 2-)
printf '%s\n' "$sorted" >"$tmp"
chmod 644 "$tmp"
mv "$tmp" "$lock"
n=$(wc -l <"$lock" | tr -d ' ')
echo "Locked $n files in $lock: $added added, $replaced replaced, $dropped dropped."
