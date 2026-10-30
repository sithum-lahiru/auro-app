import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  realpathSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, before, describe, test } from 'node:test';
import {
  Fail,
  assertSameRepo,
  buildPayload,
  canReviewInPlace,
  check,
  describeRound,
  draftHash,
  excerpt,
  fenceFor,
  isOwnWorktree,
  isReplyOnly,
  main,
  parseFlags,
  parsePatch,
  parseTarget,
  post,
  prepareWorktree,
  remoteFor,
  removeWorktree,
  roundCommits,
  summarizeReviews,
  templateProblems,
} from './review.mjs';

// A patch in the shape GitHub's API returns it: no trailing newline, a blank
// context line is a single space.
const PATCH = [
  '@@ -10,6 +10,7 @@ export function a() {',
  ' ten',
  '-eleven (old)',
  '+eleven (new)',
  '+eleven and a half',
  ' ',
  ' thirteen',
  ' fourteen',
  ' fifteen',
  '@@ -40,3 +41,3 @@ export function b() {',
  ' forty',
  '-forty-one (old)',
  '+forty-one (new)',
  '\\ No newline at end of file',
].join('\n');

const filesWith = (path = 'src/a.ts', patch = PATCH) =>
  new Map([[path, { filename: path, hunks: parsePatch(patch) }]]);

describe('parseTarget', () => {
  test('accepts a number, #number and this-repo URLs in the forms people copy', () => {
    assert.deepEqual(parseTarget('196'), { pr: 196, host: null, repo: null });
    assert.equal(parseTarget('#196').pr, 196);
    for (const tail of [
      '',
      '/',
      '/files',
      '/commits/abc123',
      '/files#diff-1',
      '#discussion_r9',
      '?w=1',
    ]) {
      const target = parseTarget(`https://github.com/Type-B-Digital/os/pull/196${tail}`);
      assert.deepEqual(target, { pr: 196, host: 'github.com', repo: 'Type-B-Digital/os' }, tail);
    }
  });

  test('keeps the repository of a URL so a foreign one can be refused', () => {
    assert.equal(parseTarget('https://github.com/cli/cli/pull/7').repo, 'cli/cli');
  });

  test('rejects anything that is not a PR', () => {
    for (const bad of ['', 'abc', '12abc', 'https://github.com/o/r/issues/5', 'o/r/pull/5', '-1']) {
      assert.throws(() => parseTarget(bad), Fail, bad);
    }
  });
});

describe('assertSameRepo', () => {
  const here = { nameWithOwner: 'Type-B-Digital/os', host: 'github.com' };

  test('allows a bare number and a URL for this repository, whatever the case', () => {
    assertSameRepo(parseTarget('5'), here);
    assertSameRepo(parseTarget('https://github.com/type-b-digital/OS/pull/5'), here);
  });

  test('refuses a URL for another repository or another host', () => {
    assert.throws(
      () => assertSameRepo(parseTarget('https://github.com/Type-B-Digital/nucleus/pull/5'), here),
      /nucleus/,
    );
    assert.throws(
      () => assertSameRepo(parseTarget('https://git.example.com/Type-B-Digital/os/pull/5'), here),
      Fail,
    );
  });
});

describe('command line', () => {
  test('each command accepts only its own options', () => {
    assert.deepEqual([...parseFlags('post', ['--pending', '--send'])], ['--pending', '--send']);
    for (const command of ['context', 'init', 'validate', 'preview', 'clean']) {
      assert.throws(() => parseFlags(command, ['--send']), /Unknown option/, command);
    }
  });

  test('a mistyped option stops post before anything runs', () => {
    for (const typo of [
      '--dryrun',
      '--dry-run',
      '--dry_run',
      '-n',
      '--sned',
      '--send=true',
      '--SEND',
      '--Send',
      ' --send',
    ]) {
      assert.throws(() => main(['post', '1', '--submit', typo]), /Unknown option/, typo);
    }
  });

  test('only real commands are commands', () => {
    for (const name of ['constructor', 'toString', '__proto__', 'frob', undefined]) {
      assert.throws(() => main([name, '1']), /usage:/, String(name));
    }
  });

  test('a bad target is rejected before the command runs', () => {
    assert.throws(() => main(['context', 'not-a-pr']), /Expected a PR number/);
  });
});

describe('main', () => {
  const here = () => ({ nameWithOwner: 'Type-B-Digital/os', host: 'github.com' });
  const recording = () => {
    const ran = [];
    const commands = Object.fromEntries(
      ['context', 'init', 'validate', 'preview', 'post', 'clean'].map((name) => [
        name,
        (target) => ran.push([name, target.pr]),
      ]),
    );
    return { ran, io: { repoInfo: here, commands } };
  };

  test('a URL for another repository stops every command, clean included', () => {
    for (const command of ['context', 'init', 'validate', 'preview', 'clean']) {
      const { ran, io } = recording();
      const foreign = 'https://github.com/Type-B-Digital/nucleus/pull/7';
      assert.throws(() => main([command, foreign], io), /nucleus/, command);
      assert.deepEqual(ran, [], command);
    }
    const { ran, io } = recording();
    assert.throws(() => main(['post', 'https://github.com/cli/cli/pull/7', '--submit'], io), Fail);
    assert.deepEqual(ran, []);
  });

  test('a number or a URL for this repository runs the command', () => {
    const { ran, io } = recording();
    main(['clean', '7'], io);
    main(['context', 'https://github.com/Type-B-Digital/os/pull/8/files'], io);
    assert.deepEqual(ran, [
      ['clean', 7],
      ['context', 8],
    ]);
  });
});

describe('parsePatch', () => {
  const [first, second] = parsePatch(PATCH);

  test('numbers added, removed and context lines on the right side', () => {
    assert.deepEqual(
      first.lines.map((l) => [l.type, l.left, l.right]),
      [
        [' ', 10, 10],
        ['-', 11, undefined],
        ['+', undefined, 11],
        ['+', undefined, 12],
        [' ', 12, 13],
        [' ', 13, 14],
        [' ', 14, 15],
        [' ', 15, 16],
      ],
    );
  });

  test('starts each hunk from its own header and skips the no-newline marker', () => {
    assert.deepEqual(
      second.lines.map((l) => [l.type, l.left, l.right]),
      [
        [' ', 40, 41],
        ['-', 41, undefined],
        ['+', undefined, 42],
      ],
    );
  });

  test('a trailing newline (git output) is not one more context line', () => {
    const withNewline = parsePatch(`${PATCH}\n`);
    assert.deepEqual(withNewline, parsePatch(PATCH));
    assert.equal(withNewline.at(-1).lines.at(-1).right, 42);
  });

  test('a second file header ends the hunk', () => {
    const two = `${PATCH}\ndiff --git a/x b/x\nindex 1..2 100644\n--- a/x\n+++ b/x\n@@ -1 +1 @@\n-a\n+b`;
    const hunks = parsePatch(two);
    assert.equal(hunks.length, 3);
    assert.equal(hunks[1].lines.length, 3);
  });

  test('no patch means no commentable lines', () => {
    assert.deepEqual(parsePatch(undefined), []);
  });
});

describe('check', () => {
  const meta = { headSha: 'head' };
  const pull = (over = {}) => ({
    viewer: 'reviewer',
    info: { headRefOid: 'head', state: 'OPEN', author: { login: 'author' }, ...over },
  });
  const draft = (comments, verdict = 'REQUEST_CHANGES') => ({ verdict, comments });
  const body = 'Thanks.\n\n### Should fix before merge\n- **S1 · It breaks.**';
  const run = (comments, { verdict, info, text = body } = {}) =>
    check({ body: text, draft: draft(comments, verdict), meta }, pull(info), filesWith());
  const good = { path: 'src/a.ts', line: 12, body: '**S1 · Should fix — it breaks.**' };

  test('accepts anchors on added, context and removed lines', () => {
    assert.deepEqual(run([good]).errors, []);
    assert.deepEqual(run([{ ...good, line: 14 }]).errors, []);
    assert.deepEqual(run([{ ...good, line: 11, side: 'LEFT' }]).errors, []);
    assert.deepEqual(run([{ ...good, startLine: 11, line: 13 }]).errors, []);
  });

  test('rejects a line outside the diff, on either side', () => {
    assert.match(run([{ ...good, line: 30 }]).errors[0], /outside the diff/);
    assert.match(run([{ ...good, line: 17 }]).errors[0], /outside the diff/);
    assert.match(run([{ ...good, line: 16, side: 'LEFT' }]).errors[0], /outside the diff/);
  });

  test('rejects a file that is not in the PR', () => {
    assert.match(run([{ ...good, path: 'src/other.ts' }]).errors[0], /not part of the PR/);
  });

  test('rejects a range that leaves its hunk or runs backwards', () => {
    assert.match(run([{ ...good, startLine: 12, line: 42 }]).errors[0], /same hunk/);
    assert.match(run([{ ...good, startLine: 13, line: 12 }]).errors[0], /below line/);
  });

  test('reports malformed entries as errors, never as a crash', () => {
    assert.match(run([null]).errors[0], /must be an object/);
    assert.match(run(['text']).errors[0], /must be an object/);
    assert.match(run([{ ...good, body: 5 }]).errors[0], /non-empty string/);
    assert.match(run([{ ...good, body: '  ' }]).errors[0], /non-empty string/);
    assert.match(run([{ ...good, line: '12' }]).errors[0], /line number/);
    assert.match(run([{ ...good, side: 'left' }]).errors[0], /LEFT or RIGHT/);
    assert.match(run('nope').errors.at(-1), /must be an array/);
    assert.match(
      check({ body, draft: null, meta }, pull(), filesWith()).errors.at(-1),
      /must be an object/,
    );
  });

  test('rejects a key it does not know, such as the API spelling of startLine', () => {
    assert.match(run([{ ...good, start_line: 11 }]).errors[0], /unknown key "start_line"/);
  });

  test('refuses a head commit that moved and a PR that is not open', () => {
    assert.match(run([good], { info: { headRefOid: 'newer' } }).errors[0], /head moved/);
    assert.match(run([good], { info: { state: 'MERGED' } }).errors[0], /MERGED/);
  });

  test('an author can only comment on their own PR', () => {
    const own = { author: { login: 'reviewer' } };
    assert.match(run([good], { info: own }).errors[0], /their own PR/);
    assert.deepEqual(run([good], { info: own, verdict: 'COMMENT' }).errors, []);
  });

  test('refuses a body that still has template leftovers', () => {
    const withComment = `${body}\n\n### Rollout notes\n<!-- Migrations, re-seeds. -->`;
    assert.match(run([good], { text: withComment }).errors[0], /template comments/);
    const commentStripped = `${body}\n\n### Rollout notes\n`;
    assert.match(
      run([good], { text: commentStripped }).errors[0],
      /empty section: "Rollout notes"/,
    );
  });

  test('a range needs at least two lines', () => {
    assert.match(run([{ ...good, startLine: 12, line: 12 }]).errors[0], /below line/);
  });

  test('refuses an empty body, and bodies GitHub would reject for length', () => {
    assert.match(run([good], { text: '' }).errors[0], /review.md is empty/);
    assert.match(
      run([good], { text: `${body}\n${'x'.repeat(65_001)}` }).errors[0],
      /GitHub allows/,
    );
    assert.match(run([{ ...good, body: 'y'.repeat(65_001) }]).errors[0], /too long/);
  });

  test('rejects an unknown verdict', () => {
    assert.match(run([good], { verdict: 'LGTM' }).errors[0], /verdict/);
  });

  test('warns about labels that do not line up, without blocking', () => {
    const result = run([{ ...good, body: '**S2** — elsewhere.' }]);
    assert.deepEqual(result.errors, []);
    assert.deepEqual(result.warnings, [
      'S2 is used inline but never appears in review.md.',
      'S1 is raised in review.md with no inline comment. Fine if the body carries the location.',
    ]);
  });

  test('a label in an "Earlier items" table needs no inline comment', () => {
    const text = `Thanks.\n\n### Earlier items\n| **S4** | Fixed |\n\n${'### Should fix before merge'}\n- **S1 · x.**`;
    assert.deepEqual(run([good], { text }).warnings, []);
  });
});

describe('templateProblems', () => {
  test('flags a leftover template comment', () => {
    assert.match(templateProblems('Hello\n<!-- fill this in -->')[0], /template comments/);
  });

  test('does not flag an HTML comment quoted inside a code block', () => {
    assert.deepEqual(templateProblems('Look:\n\n```md\n<!-- quoted -->\n```\n\nDone.'), []);
  });

  test('flags a heading with nothing under it, and an empty details block', () => {
    const body =
      'Hi.\n\n### Blockers\n\n### Housekeeping\n- one\n\n<details><summary>Reproductions</summary>\n\n</details>';
    assert.deepEqual(templateProblems(body), [
      'review.md has an empty section: "Blockers". Remove it.',
      'review.md has an empty <details> block. Remove it.',
    ]);
  });

  test('a heading that introduces a deeper heading is not empty', () => {
    assert.deepEqual(templateProblems('## Findings\n\n### Blockers\n- one'), []);
  });

  test('a heading inside a code block is not a section', () => {
    assert.deepEqual(templateProblems('Text.\n\n```\n### Not a heading\n```'), []);
  });
});

describe('review history', () => {
  // Shaped like PR 119: a real review, an approval at the head, then a thread reply.
  const reviews = [
    {
      id: 1,
      user: { login: 'me' },
      state: 'CHANGES_REQUESTED',
      commit_id: 'aaa',
      body: 'Please fix.',
    },
    { id: 2, user: { login: 'me' }, state: 'APPROVED', commit_id: 'head', body: '' },
    { id: 3, user: { login: 'me' }, state: 'COMMENTED', commit_id: 'aaa', body: '' },
    { id: 4, user: { login: 'author' }, state: 'COMMENTED', commit_id: 'aaa', body: '' },
    // Shaped like PR 94: a real review with no body, only top-level comments.
    { id: 5, user: { login: 'other' }, state: 'COMMENTED', commit_id: 'aaa', body: '' },
    { id: 6, user: { login: 'me' }, state: 'PENDING', commit_id: 'head', body: 'draft' },
  ];
  const comments = [
    { pull_request_review_id: 1, in_reply_to_id: null },
    { pull_request_review_id: 3, in_reply_to_id: 100 },
    { pull_request_review_id: 4, in_reply_to_id: 100 },
    { pull_request_review_id: 5, in_reply_to_id: null },
    { pull_request_review_id: 5, in_reply_to_id: null },
  ];

  test('a review whose comments are all replies is a reply, not a review', () => {
    assert.equal(isReplyOnly(reviews[2], comments), true);
    assert.equal(isReplyOnly(reviews[3], comments), true);
  });

  test('a review with a verdict or a body is a review, even if its comments all answer threads', () => {
    const replies = [{ pull_request_review_id: 9, in_reply_to_id: 100 }];
    const round2 = { id: 9, user: { login: 'me' }, commit_id: 'bbb' };
    assert.equal(
      isReplyOnly({ ...round2, state: 'CHANGES_REQUESTED', body: 'B1 fixed.' }, replies),
      false,
    );
    assert.equal(isReplyOnly({ ...round2, state: 'APPROVED', body: '' }, replies), false);
    assert.equal(
      isReplyOnly({ ...round2, state: 'COMMENTED', body: 'See inline.' }, replies),
      false,
    );
    assert.equal(isReplyOnly({ ...round2, state: 'COMMENTED', body: '' }, replies), true);
  });

  test('one top-level comment among replies makes it a review', () => {
    const mixed = [
      { pull_request_review_id: 9, in_reply_to_id: 100 },
      { pull_request_review_id: 9, in_reply_to_id: null },
    ];
    assert.equal(isReplyOnly({ id: 9, state: 'COMMENTED', body: '' }, mixed), false);
  });

  test('an empty body does not make a review a reply', () => {
    assert.equal(isReplyOnly(reviews[1], comments), false);
    assert.equal(isReplyOnly(reviews[4], comments), false);
  });

  test('the last review is the last REAL one, and replies are only counted', () => {
    const summary = summarizeReviews(reviews, comments, 'me');
    assert.equal(summary.last.id, 2);
    assert.deepEqual(
      summary.mine.map((r) => r.id),
      [1, 2],
    );
    assert.deepEqual(
      summary.real.map((r) => r.id),
      [1, 2, 5],
    );
    assert.equal(summary.replies, 2);
    assert.equal(summary.pending.id, 6);
  });

  test('someone who has only replied has not reviewed', () => {
    assert.equal(summarizeReviews(reviews, comments, 'author').last, undefined);
  });
});

describe('roundCommits', () => {
  const commit = (sha, parents = ['p']) => ({
    sha,
    parents,
    authored: `date-${sha}`,
    subject: `subject ${sha}`,
  });
  const branch = [commit('a'), commit('b'), commit('c'), commit('m', ['c', 'main']), commit('d')];
  const shas = (list) => list.map((c) => c.sha);
  const nothing = { own: [], replays: [], copies: [], merges: [] };

  test('lists the PR commits after the reviewed one', () => {
    const round = roundCommits(branch, 'b');
    assert.equal(round.rewritten, false);
    assert.deepEqual(shas(round.own), ['c', 'd']);
  });

  test('keeps a merge from the base branch apart from the PR own commits', () => {
    assert.deepEqual(shas(roundCommits(branch, 'b').merges), ['m']);
  });

  test('a reviewed commit that is gone means the branch was rewritten', () => {
    assert.deepEqual(roundCommits(branch, 'before-rebase'), { rewritten: true, ...nothing });
  });

  test('nothing since the head', () => {
    assert.deepEqual(roundCommits(branch, 'd'), { rewritten: false, ...nothing });
  });

  // Shaped like PR 181: a rebase replayed main's commits onto the branch, so
  // they are in the PR's commit list under new shas.
  test('a copy of a base-branch commit is not the PR own work', () => {
    const onMain = { ...commit('main-sha'), authored: 'date-x', subject: 'feat: other PR (#162)' };
    const copy = { ...commit('new-sha'), authored: 'date-x', subject: 'feat: other PR (#162)' };
    const round = roundCommits([commit('a'), copy, commit('b')], 'a', [onMain]);
    assert.deepEqual(shas(round.copies), ['new-sha']);
    assert.deepEqual(shas(round.own), ['b']);
  });

  test('the same subject at a different time is a different commit', () => {
    const onMain = { ...commit('main-sha'), authored: 'date-x', subject: 'fix: typo' };
    const mine = { ...commit('mine'), authored: 'date-y', subject: 'fix: typo' };
    const round = roundCommits([commit('a'), mine], 'a', [onMain]);
    assert.deepEqual(shas(round.copies), []);
    assert.deepEqual(shas(round.own), ['mine']);
  });
});

describe('round description', () => {
  const commit = (sha, over = {}) => ({
    sha: `${sha}0000000`,
    parents: ['p'],
    authored: `date-${sha}`,
    subject: `subject ${sha}`,
    ...over,
  });
  const round = (prCommits, lastSha, baseCommits = []) =>
    describeRound({ prCommits, baseCommits, lastSha, headSha: 'head0000000', base: 'main' }).join(
      '\n',
    );

  test('a replay of a commit the reviewer already saw is not new work', () => {
    const early = commit('a');
    const replay = { ...commit('z'), authored: early.authored, subject: early.subject };
    const result = roundCommits([early, commit('b'), replay, commit('c')], commit('b').sha);
    assert.deepEqual(
      result.replays.map((c) => c.sha),
      [replay.sha],
    );
    assert.deepEqual(
      result.own.map((c) => c.sha),
      [commit('c').sha],
    );
  });

  test('the same author date with another subject is not a copy', () => {
    const onMain = commit('m', { authored: 'same-second', subject: 'feat: theirs (#1)' });
    const mine = commit('x', { authored: 'same-second', subject: 'fix: mine' });
    assert.deepEqual(roundCommits([commit('a'), mine], commit('a').sha, [onMain]).copies, []);
  });

  test('lists own commits with the commands to read and size exactly them', () => {
    const text = round([commit('a'), commit('b'), commit('c')], commit('a').sha);
    assert.match(text, /own commits since then \(2\)/);
    assert.match(text, /git show b0000000 c0000000/);
    assert.match(text, /git show --shortstat --format='%h %s' b0000000 c0000000/);
  });

  test('keeps base-branch copies out of the commands', () => {
    const onMain = commit('m', { authored: 'd', subject: 'feat: theirs (#1)' });
    const copy = commit('k', { authored: 'd', subject: 'feat: theirs (#1)' });
    const text = round([commit('a'), copy, commit('b')], commit('a').sha, [onMain]);
    assert.match(text, /Copies of main commits.*\(1\)/);
    assert.match(text, /git show b0000000\n/);
    assert.doesNotMatch(text, /git show [^\n]*k0000000/);
  });

  test('says so when the branch was rewritten', () => {
    const text = round([commit('a'), commit('b')], 'gone');
    assert.match(text, /no longer on the branch/);
    assert.match(text, /full review/);
    assert.doesNotMatch(text, /git show/);
  });

  test('falls back to a full review when GitHub cannot list all the commits', () => {
    const many = Array.from({ length: 250 }, (_, i) => commit(`c${i}`));
    const text = round(many, many[0].sha);
    assert.match(text, /250 or more commits/);
    assert.doesNotMatch(text, /git show/);
  });

  test('with nothing of its own since the review, prints no read command', () => {
    const merge = commit('m', { parents: ['a', 'main'] });
    const text = round([commit('a'), merge], commit('a').sha);
    assert.match(text, /\(none\)/);
    assert.match(text, /Merges from main \(1\)/);
    assert.doesNotMatch(text, /git show/);
  });
});

describe('canReviewInPlace', () => {
  test('only at the PR head with no tracked edits', () => {
    assert.equal(canReviewInPlace('head', 'head', ''), true);
    assert.equal(canReviewInPlace('head', 'head', ' M src/a.ts'), false);
    assert.equal(canReviewInPlace('other', 'head', ''), false);
  });
});

describe('post', () => {
  const body = 'Thanks.\n\n### Should fix before merge\n- **S1 · It breaks.**';
  const draft = {
    verdict: 'REQUEST_CHANGES',
    comments: [
      { path: 'src/a.ts', startLine: 11, line: 12, body: ' **S1 · Should fix — it breaks.** ' },
    ],
  };
  const fixture = (over = {}) => {
    const calls = { sent: [], saved: [], recorded: [], lines: [] };
    const meta = {
      repo: 'o/r',
      headSha: 'head',
      previewHash: draftHash(body, draft),
      ...over.meta,
    };
    const io = {
      loadDraft: () => ({ dir: '/drafts/pr-1', meta, body, draft: over.draft ?? draft }),
      loadPr: () => ({
        repo: 'o/r',
        viewer: 'reviewer',
        info: {
          headRefOid: 'head',
          state: 'OPEN',
          author: { login: 'author' },
          url: 'URL',
          ...over.info,
        },
      }),
      changedFiles: () => filesWith(),
      pendingReview: () => over.pending ?? undefined,
      savePayload: (dir, payload) => {
        calls.saved.push(payload);
        return `${dir}/payload.json`;
      },
      send: (repo, pr, file) => {
        calls.sent.push({ repo, pr, file });
        return { id: 9, state: 'PENDING', html_url: 'REVIEW-URL' };
      },
      recordPosted: (dir, _meta, posted) => calls.recorded.push(posted),
      log: (line) => calls.lines.push(line),
    };
    return { io, calls };
  };
  const target = { pr: 1, host: null, repo: null };
  const flags = (...names) => new Set(names);

  test('without --send it rehearses: builds the payload and sends nothing', () => {
    for (const mode of ['--pending', '--submit']) {
      const { io, calls } = fixture();
      const result = post(target, flags(mode), io);
      assert.equal(result.sent, false);
      assert.deepEqual(calls.sent, []);
      assert.deepEqual(calls.recorded, []);
      assert.equal(calls.saved.length, 1);
      assert.match(calls.lines.join('\n'), /Nothing was sent/);
    }
  });

  test('with --send it sends exactly once and records the result', () => {
    const { io, calls } = fixture();
    const result = post(target, flags('--pending', '--send'), io);
    assert.equal(result.sent, true);
    assert.deepEqual(calls.sent, [{ repo: 'o/r', pr: 1, file: '/drafts/pr-1/payload.json' }]);
    assert.equal(calls.recorded[0].url, 'REVIEW-URL');
  });

  test('--pending never carries a verdict, so GitHub keeps it private', () => {
    const { io, calls } = fixture();
    post(target, flags('--pending', '--send'), io);
    assert.equal('event' in calls.saved[0], false);
  });

  test('the payload is what was previewed: pinned commit, trimmed bodies, range mapped', () => {
    const { io, calls } = fixture();
    post(target, flags('--submit', '--send'), io);
    assert.deepEqual(calls.saved[0], {
      commit_id: 'head',
      body,
      event: 'REQUEST_CHANGES',
      comments: [
        {
          path: 'src/a.ts',
          line: 12,
          side: 'RIGHT',
          start_line: 11,
          start_side: 'RIGHT',
          body: '**S1 · Should fix — it breaks.**',
        },
      ],
    });
  });

  test('a pending review carries no verdict', () => {
    assert.equal('event' in buildPayload({ headSha: 'h' }, body, draft, false), false);
  });

  const refuses = (name, over, pattern, ...names) =>
    test(name, () => {
      const { io, calls } = fixture(over);
      assert.throws(() => post(target, flags(...names), io), pattern);
      assert.deepEqual(calls.sent, []);
    });

  refuses(
    'refuses a draft edited after its preview',
    { meta: { previewHash: 'stale' } },
    /changed after the last preview/,
    '--submit',
    '--send',
  );
  refuses(
    'refuses a draft that was never previewed',
    { meta: { previewHash: undefined } },
    /changed after the last preview/,
    '--submit',
    '--send',
  );
  refuses(
    'refuses when the head commit moved',
    { info: { headRefOid: 'newer' } },
    /draft has errors/,
    '--submit',
    '--send',
  );
  refuses(
    'refuses when a pending review already exists',
    { pending: { id: 77 } },
    /already have a pending review/,
    '--pending',
    '--send',
  );
  refuses(
    'refuses a draft that was already posted',
    { meta: { posted: { url: 'OLD' } } },
    /already posted/,
    '--submit',
    '--send',
  );
  refuses(
    'refuses a verdict on your own PR',
    { info: { author: { login: 'reviewer' } } },
    /draft has errors/,
    '--submit',
    '--send',
  );
  refuses(
    'refuses to submit over an existing pending review',
    { pending: { id: 77 } },
    /already have a pending review/,
    '--submit',
    '--send',
  );
  refuses(
    'refuses to save a posted draft again as pending',
    { meta: { posted: { url: 'OLD' } } },
    /already posted/,
    '--pending',
    '--send',
  );
  refuses('needs exactly one of --pending and --submit (neither)', {}, /exactly one/, '--send');
  refuses(
    'needs exactly one of --pending and --submit (both)',
    {},
    /exactly one/,
    '--pending',
    '--submit',
    '--send',
  );
});

describe('preview excerpt', () => {
  const file = filesWith().get('src/a.ts');

  test('shows the commented lines with three lines of lead-in', () => {
    assert.equal(
      excerpt(file, { line: 14 }),
      ['+eleven (new)', '+eleven and a half', ' ', ' thirteen'].join('\n'),
    );
  });

  test('the fence is longer than any run of backticks in the excerpt', () => {
    assert.equal(fenceFor('plain'), '```');
    assert.equal(fenceFor(' ```ts\n code\n ```'), '````');
    assert.equal(fenceFor('+````md'), '`````');
  });
});

describe('remoteFor', () => {
  const remotes = [
    'fork\tgit@github.com:someone/os.git (fetch)',
    'upstream\tgit@github.com:Type-B-Digital/os.git (fetch)',
    'upstream\tgit@github.com:Type-B-Digital/os.git (push)',
  ].join('\n');

  test('finds the remote that points at the repository, whatever it is called', () => {
    assert.equal(remoteFor('Type-B-Digital/os', remotes), 'upstream');
    assert.equal(
      remoteFor('Type-B-Digital/os', 'origin\thttps://github.com/type-b-digital/os (fetch)'),
      'origin',
    );
  });

  test('falls back to origin', () => {
    assert.equal(remoteFor('Type-B-Digital/other', remotes), 'origin');
  });
});

describe('review worktrees', () => {
  let repo;
  let first;
  let second;
  const git = (...args) => execFileSync('git', ['-C', repo, ...args], { encoding: 'utf8' }).trim();
  const head = (dir = repo) =>
    execFileSync('git', ['-C', dir, 'rev-parse', 'HEAD'], { encoding: 'utf8' }).trim();
  const worktree = () => join(repo, '.claude/reviews/pr-1/worktree');

  before(() => {
    repo = realpathSync(mkdtempSync(join(tmpdir(), 'review-skill-')));
    git('init', '--quiet', '--initial-branch=work');
    const commit = (name) => {
      writeFileSync(join(repo, 'file.txt'), name);
      git('add', 'file.txt');
      git(
        '-c',
        'user.name=t',
        '-c',
        'user.email=t@example.com',
        '-c',
        'commit.gpgsign=false',
        'commit',
        '--quiet',
        '--no-verify',
        '-m',
        name,
      );
      return head();
    };
    first = commit('first');
    second = commit('second');
  });

  after(() => rmSync(repo, { recursive: true, force: true }));

  const reviewerCheckoutUntouched = () => {
    assert.equal(git('symbolic-ref', '--short', 'HEAD'), 'work');
    assert.equal(head(), second);
  };

  test('a plain directory inside the repository is not a worktree', () => {
    mkdirSync(worktree(), { recursive: true });
    assert.equal(isOwnWorktree(worktree(), repo), false);
    // The repository itself is not a review worktree either.
    assert.equal(isOwnWorktree(repo, repo), false);
  });

  test('a leftover directory stops init instead of moving the reviewer checkout', () => {
    assert.throws(() => prepareWorktree(repo, worktree(), first), /not a review worktree/);
    reviewerCheckoutUntouched();
  });

  test('a leftover directory stops clean too', () => {
    assert.throws(() => removeWorktree(repo, worktree()), /not a review worktree/);
    assert.equal(existsSync(worktree()), true);
    rmSync(worktree(), { recursive: true });
  });

  // Three folders that answer git like a repository without being a review
  // worktree. Each would hand `checkout --detach` the reviewer's own HEAD, or
  // some other repository's.
  const impostors = {
    'a symlink to the checkout': () => symlinkSync(repo, worktree()),
    'a folder whose .git file points at the main .git': () => {
      mkdirSync(worktree(), { recursive: true });
      writeFileSync(join(worktree(), '.git'), `gitdir: ${join(repo, '.git')}\n`);
    },
    'a separate repository nested in the folder': () => {
      mkdirSync(worktree(), { recursive: true });
      execFileSync('git', ['-C', worktree(), 'init', '--quiet']);
    },
  };
  for (const [name, build] of Object.entries(impostors)) {
    test(`${name} is refused by init and clean`, () => {
      build();
      try {
        assert.equal(isOwnWorktree(worktree(), repo), false);
        assert.throws(() => prepareWorktree(repo, worktree(), first), /not a review worktree/);
        assert.throws(() => removeWorktree(repo, worktree()), /not a review worktree/);
        reviewerCheckoutUntouched();
        assert.equal(git('status', '--porcelain', '--untracked-files=no'), '');
      } finally {
        rmSync(worktree(), { recursive: true, force: true });
      }
    });
  }

  test('creates a detached worktree at the PR head and leaves the reviewer checkout alone', () => {
    assert.match(prepareWorktree(repo, worktree(), first), /new worktree/);
    assert.equal(isOwnWorktree(worktree(), repo), true);
    // A folder inside the worktree answers git too, but is not its root.
    mkdirSync(join(worktree(), 'inner'));
    assert.equal(isOwnWorktree(join(worktree(), 'inner'), repo), false);
    rmSync(join(worktree(), 'inner'), { recursive: true });
    assert.equal(head(worktree()), first);
    reviewerCheckoutUntouched();
  });

  test('moves an existing worktree to a new head, and does nothing when already there', () => {
    assert.match(prepareWorktree(repo, worktree(), second), /moved to the new head/);
    assert.equal(head(worktree()), second);
    assert.equal(prepareWorktree(repo, worktree(), second), null);
    reviewerCheckoutUntouched();
  });

  test('clean refuses while the worktree holds uncommitted files, then removes it', () => {
    writeFileSync(join(worktree(), 'x.review-repro.spec.ts'), '');
    assert.throws(() => removeWorktree(repo, worktree()), /not committed/);
    rmSync(join(worktree(), 'x.review-repro.spec.ts'));
    assert.equal(removeWorktree(repo, worktree()), true);
    assert.equal(existsSync(worktree()), false);
    assert.equal(removeWorktree(repo, worktree()), false);
    reviewerCheckoutUntouched();
  });

  test('a worktree whose folder was deleted by hand gets a hint, not a raw git error', () => {
    prepareWorktree(repo, worktree(), first);
    rmSync(worktree(), { recursive: true });
    assert.throws(() => prepareWorktree(repo, worktree(), first), /git worktree prune/);
    git('worktree', 'prune');
    reviewerCheckoutUntouched();
  });
});
