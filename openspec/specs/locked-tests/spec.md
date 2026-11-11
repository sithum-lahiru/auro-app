# locked-tests Specification

## Purpose
How a T2 change's acceptance tests are written and locked (ADR-008), and how a plan amendment adds tests to a lock, or changes a locked test on purpose, without rewriting the rest.

## Requirements

### Requirement: A first lock covers every file

`scripts/lock-tests.sh <change>` SHALL write one `<sha256>  <path>` line per file under `tests/acceptance/<change>/` that is on disk and that git tracks, or that is untracked and not ignored, sorted by path, when the change has no `tests.lock`. An ignored file is never locked.

#### Scenario: a first lock

- **WHEN** `tests/acceptance/auro-99-probe/` holds two files and `openspec/changes/auro-99-probe/tests.lock` doesn't exist, and `scripts/lock-tests.sh auro-99-probe` runs
- **THEN** it exits 0, `tests.lock` has two lines sorted by path, and `scripts/check-locked-tests.sh auro-99-probe` exits 0

#### Scenario: an ignored file

- **WHEN** `tests/acceptance/auro-99-probe/__pycache__/` exists from a local `pytest` run, and `.gitignore` ignores it
- **THEN** `tests.lock` has no line for any file in it, and `scripts/check-locked-tests.sh auro-99-probe` exits 0

#### Scenario: naming a file before anything is locked

- **WHEN** no `tests.lock` exists and the run names a file
- **THEN** it exits 1, saying nothing is locked yet, and writes no lock

### Requirement: Locking only adds to an existing lock

When `tests.lock` exists, `scripts/lock-tests.sh` SHALL keep every line, add a line for each file not yet listed, and exit 1 without writing if a listed file changed or is gone and the run didn't name it.

#### Scenario: a new file

- **WHEN** `tests.lock` lists two files, a third is added, and `scripts/lock-tests.sh auro-99-probe` runs
- **THEN** it exits 0, `git diff` of `tests.lock` shows one added line and no removed line, and `scripts/check-locked-tests.sh auro-99-probe` exits 0

#### Scenario: an edited locked file

- **WHEN** one byte of a locked file changes and the run names no file
- **THEN** it exits 1, naming that file, and `tests.lock` is unchanged

#### Scenario: a removed locked file

- **WHEN** a locked file is deleted, with a plain `rm` or with `git rm`, and the run names no file
- **THEN** it exits 1, naming that file, and `tests.lock` is unchanged

### Requirement: A locked line changes only for a named file

`scripts/lock-tests.sh <change> <file>...` SHALL rehash each named file that is in `tests.lock`, drop the line of a named file that is gone, and exit 1 without writing if a named file isn't in the lock.

#### Scenario: replacing a named file

- **WHEN** one locked file changes and the run names it
- **THEN** it exits 0, and `git diff` of `tests.lock` changes that file's line and no other

#### Scenario: dropping a named file

- **WHEN** a locked file is deleted, with a plain `rm` or with `git rm`, and the run names it
- **THEN** it exits 0, and `git diff` of `tests.lock` removes that file's line and no other. `scripts/check-locked-tests.sh auro-99-probe` exits 1, naming the file, until the deletion is staged, and exits 0 after

#### Scenario: naming a file that isn't locked

- **WHEN** the run names a file that `tests.lock` doesn't list
- **THEN** it exits 1, saying the file isn't locked, and `tests.lock` is unchanged

### Requirement: A run matches the change's lock

`/tests-from-plan` SHALL run without a requirement only on a change whose feature branch has no `tests.lock`, and with a requirement only on one that has it, and SHALL stop when that branch's folder and its lock don't list the same files. It SHALL check both before spawning the test author.

#### Scenario: a first run

- **WHEN** the skill runs with only a change name, and the feature branch has no `tests.lock` for that change and no file in `tests/acceptance/<change>/`
- **THEN** it spawns the author for the whole change and locks every file the author wrote, as it does today

#### Scenario: a committed file before the first run

- **WHEN** the skill runs with only a change name, and the feature branch has no `tests.lock` for that change but already holds a committed file in `tests/acceptance/<change>/`
- **THEN** the skill stops before spawning the author, naming the file

#### Scenario: a rerun without a requirement

- **WHEN** the skill runs with only a change name, and the feature branch already has that change's `tests.lock`
- **THEN** the skill stops before spawning the author, asking for the amended requirement

#### Scenario: a requirement before anything is locked

- **WHEN** the skill runs with a requirement, and the feature branch has no `tests.lock` for that change
- **THEN** the skill stops before spawning the author, saying a first run covers the whole change

#### Scenario: a file the lock doesn't list

- **WHEN** the feature branch's `tests/acceptance/<change>/` holds a committed file that its `tests.lock` doesn't list, and the skill runs with a requirement
- **THEN** the skill stops before spawning the author, naming the file

### Requirement: An amendment adds tests for one requirement

`/tests-from-plan <change> "<requirement>"` SHALL have the test author test only the requirement's scenarios that no locked test covers yet, in new files besides any that `--replace` names. It SHALL stop before locking if any other existing file changed, and before committing unless the lock's added lines name exactly the files the author wrote or replaced.

#### Scenario: new tests in a new file

- **WHEN** the skill runs with a requirement on a locked change, and the author writes one new file
- **THEN** the skill locks it, the commit's `tests.lock` diff shows only added lines, and the commit's message is `test: lock tests for "<requirement>"`

#### Scenario: a requirement that's partly locked

- **WHEN** the requirement has ten scenarios, nine of them already tested by locked tests named after them, and the skill runs with that requirement
- **THEN** the new file tests only the tenth scenario, and the author's report names the locked test for each of the other nine

#### Scenario: a lock line for a file the author didn't write

- **WHEN** `tests.lock` gains a line for a file that step 5 didn't list as new and `--replace` doesn't name
- **THEN** the skill stops before committing, naming the file

#### Scenario: a new file with no lock line

- **WHEN** step 5 listed a new file and `tests.lock` gains no line for it, as when the lock script wrote into another checkout
- **THEN** the skill stops before committing, naming the file

#### Scenario: a new file in a new subfolder

- **WHEN** the author writes its new file in a subfolder that didn't exist before
- **THEN** step 5 lists the file itself, not the subfolder, and the lock gains a line for that file

#### Scenario: an existing file changed

- **WHEN** the author edits a file that was already in the folder, and `--replace` doesn't name it
- **THEN** the skill stops before locking, names the file, and pushes nothing

#### Scenario: a requirement that isn't in the plan

- **WHEN** no `### Requirement:` heading in the feature branch's `openspec/changes/<change>/specs/` matches the requirement
- **THEN** the skill stops before spawning the author, saying the amendment must merge first

### Requirement: An amendment can replace named locked tests

`/tests-from-plan <change> "<requirement>" --replace <file>...` SHALL let the test author edit only the named locked files, besides writing new ones, SHALL show the reviewer each named file's diff before committing, and SHALL relock only those, naming each in the commit's message.

#### Scenario: a named file is rewritten

- **WHEN** the skill runs with `--replace` naming one locked file, and the author edits that file
- **THEN** the skill shows that file's diff, the commit's `tests.lock` diff changes that file's line and adds lines only for new files, and the commit's message has a `Replaces` line naming the file

#### Scenario: replacing a file that isn't locked

- **WHEN** `--replace` names a file that the feature branch's `tests.lock` doesn't list
- **THEN** the skill stops before spawning the author, naming the file
