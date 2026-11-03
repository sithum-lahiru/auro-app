#!/usr/bin/env bash
# Checks the name of each branch a push writes to, so a push from a detached HEAD
# checks where it goes, not HEAD (ADR-003). The pre-push hook runs this, and git
# gives it one "<local ref> <local sha> <remote ref> <remote sha>" line per ref.
# Usage: scripts/check-pushed-branches.sh < refs
set -euo pipefail

while read -r _ local_sha remote_ref _; do
  # Tags have no naming rule, and deleting a badly named branch is fine.
  [[ "$remote_ref" == refs/heads/* ]] || continue
  [[ "$local_sha" =~ ^0+$ ]] && continue
  "$(dirname "$0")/check-branch.sh" "${remote_ref#refs/heads/}"
done
