# Deviations: AURO-210 Claude through the gateway, as an approved model on UAT

- **Low.** The plan said DAE keeps a placeholder Anthropic key, in proposal.md's non-goals and design.md's Risks, so a Model C call there would be refused. In fact DAE's gateway has held real OpenAI and Anthropic keys since AURO-8, set on 16 Nov (`docs/DEPLOYMENT.md`, "Adding the gateway to the running DAE"). Thahsan found this in the final PR's review. So ADR-036's Decision covers DAE too, with fictional data only. Its consequences say that `model-c` gets 403 `unknown_resource` on DAE until DAE's database is rebuilt with the tech lead's go-ahead, and reaches Anthropic after that. `config.yaml`'s header comment now says DAE has real keys. The plan's text is left as it was approved.
- **Low.** Task 0.5's check names the plan PR, but the comment on AURO-74 (2 Dec) is linked from the final PR's description, because #516 merged first.
- **Low.** Task 1.5 also changes `cmd/authorizer/parity_test.go`, a unit test that pins Northwind's gateway cases at 22. The two Model C cases make 24, and its comment names them. tasks.md lists the cases file but not this count.
- **Low.** Task 2.1's check can't be met in full on Windows.
  - **`make check`:** it fails only on tests this change doesn't touch, all Windows-only. They're `internal/api`'s `TestEvidenceDownloadRowFailureIsNotAFileFailure`, `internal/evidence`'s `TestFile` and `connect`'s `test_config`. `internal/approvals` passed alone (342 s) after the full run's 10-minute limit cut it off, and `make check-console` passed alone (84 files, 565 tests) after vitest's Windows worker timeouts.
  - **AURO-210's locked suite:**
    - The stack tests passed in WSL, from a test binary cross-compiled for Linux. On Windows the harness hands `docker` only `PATH`, `HOME`, `DOCKER_*` and `XDG_*`, so the CLI can't find `buildx` and the Authorizer's BuildKit build fails.
    - "The approved list names it", "the seed's row" and "no rule names it" passed on Windows.
    - "The intake agent calls Model C" and "personal information goes to Model Y" build `authorizer` without `.exe`, so they can't run on Windows. `cmd/authorizer`'s cases test passes on the same two decisions.
    - "UAT's key stays out of the repo" can't run either: `trivy` crashes on a deep path in the local `python/.venv`, and WSL has no `trivy`. A scan of `deploy/` and `docs/` was clean.
    - CI's `locked-tests` job runs all of them on Linux (task 2.2).

## Task 0.3: the live check's answers

Run on 2 Dec 2026 at 17:08 UTC, from Kasun's laptop beside `make up`. It used the pinned `agentgateway` v1.7.0 image on port 4001, with a throwaway copy of `config.yaml` whose `target-model-x` references `anthropic` and `claude-sonnet-5-5`, and the key from Vaultwarden read into the shell without echo. The intake agent's token came from the local realm, and every call went to `model-x`, so each one passed the real Authorizer. The script printed only statuses and short fields, and the config copy was deleted afterwards.

| # | Request | Answer |
|---|---|---|
| 1 | Plain: "Say hello" | 200, `model` `claude-sonnet-5-5`, `finish_reason` `stop`, a 57-character reply |
| 2 | The same with `"temperature": 0.2` | 400, `` `temperature` is deprecated for this model. `` |
| 3 | Streamed | 200, five `chat.completion.chunk` events, the last line `data: [DONE]` |
| 4 | A tool request with `tool_choice: "auto"` and a prompt asking for the tool | 200, `finish_reason` `tool_calls`, `search_cases` in `tool_calls[0].function.name` |
| 5 | The same tool request forced to `search_cases` | 400, `tool_choice: type "tool" and "any" are not supported for this model.` |

No answer held a `thinking` block, a `reasoning` field or a `refusal`. The gateway's translation returned Chat Completions shapes for both 200s and the stream.

What follows for the plan:

- **The plain and streamed requests work through the gateway as it is,** so design.md's first stop-and-amend line doesn't apply, and no config change beyond the plan's is needed.
- **The gateway passes a caller's `temperature` and forced `tool_choice` on, and Anthropic's 400 comes back to the caller as a 400 with Anthropic's message.** That's as design.md's Risks expected. A Chat Completions client that sends either fails on `model-c`, so the CMHC build's client must send neither. `model-gateway`'s walkthrough already sends `model-c`'s tool call on `auto`.
- **Adaptive thinking didn't show.** Whatever Sonnet 5.5 thought, the translated answer carried only the reply.
