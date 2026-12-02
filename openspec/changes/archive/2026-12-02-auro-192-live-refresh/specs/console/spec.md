## ADDED Requirements

### Requirement: Screens refresh while the console is in use

While the tab is visible, the console SHALL ask again every 10 seconds for each Approvals tab, the Waiting tab's count, the sidebar's waiting count, and the Overview's pending approvals and Recent decisions. A failed refresh SHALL keep what's on screen.

#### Scenario: a decision made elsewhere (unit test)

- **WHEN** an admin's Waiting tab lists scene 4's approval, the sidebar shows 1, and Jordan Blake approves it from another browser
- **THEN** within 10 seconds, with no input, the Waiting tab no longer lists it and the sidebar shows no count

#### Scenario: Waiting's count on another tab (unit test)

- **WHEN** an admin is on the Decided tab, the Waiting tab's count reads 1, and Jordan Blake approves that approval from another browser
- **THEN** within 10 seconds, with no input, the Decided tab lists it and the Waiting tab's count reads 0

#### Scenario: a new approval (unit test)

- **WHEN** an auditor has `/overview` open with no approval waiting, and Maya Chen's agent opens one
- **THEN** within 10 seconds the banner shows it and the waiting tile reads 1

#### Scenario: a hidden tab doesn't ask (unit test)

- **WHEN** `/approvals` is open and the tab is hidden for 60 seconds
- **THEN** the console makes no request in that time, and asks again once the tab is visible

#### Scenario: a failed refresh keeps the list (unit test)

- **WHEN** the Waiting tab has loaded, and a refresh answers 500
- **THEN** the table still shows the rows it had, with no error

#### Scenario: the approval leaves the inbox in the browser

- **WHEN** `/approvals` shows scene 4's approval, the API stops listing it, and the page's clock moves 10 seconds
- **THEN** the row is gone, with no navigation or focus change

### Requirement: Refresh pauses when idle or paged

With no pointer, key or wheel input for 15 minutes, refresh SHALL pause, so the registry's idle rule can still end the session. The next input SHALL ask once at once and resume it. A list with more than one page loaded SHALL NOT refresh until it's back to one page. Leaving an Approvals tab SHALL cut it back to its first page.

#### Scenario: idle pauses refresh (unit test)

- **WHEN** `/approvals` is visible with no input for 15 minutes, and then a key is pressed
- **THEN** the console makes no request from minute 15 until the key press, then asks for the Waiting tab once at once, and every 10 seconds after

#### Scenario: a second page stops refresh (unit test)

- **WHEN** the Decided tab has a second page loaded
- **THEN** the console makes no request for the Decided list in the next 60 seconds, and still asks for the Waiting tab's count and the sidebar's every 10 seconds

#### Scenario: leaving a tab drops its later pages (unit test)

- **WHEN** the Decided tab has a second page loaded, and the admin switches to Waiting and back to Decided
- **THEN** Decided shows its first page only, and asks for it again every 10 seconds

### Requirement: Times on screen move each minute

A pending approval's Waiting on Approvals, the waiting tile's oldest age on the Overview, and the expiry line in the approval panel and the Overview's banner SHALL be worked out again at each minute boundary, even when no data changes.

#### Scenario: a minute passes (unit test)

- **WHEN** Waiting shows "9 min" for scene 4's pending approval, and a minute passes with no data change
- **THEN** it shows "10 min"

#### Scenario: the oldest age moves (unit test)

- **WHEN** the waiting tile's oldest age reads "9 min", and a minute passes with no data change and no refresh
- **THEN** it reads "10 min"

#### Scenario: an expiry counts down (unit test)

- **WHEN** the approval panel, or the Overview's banner, shows "Expires in 2 minutes", and a minute passes with no data change
- **THEN** it shows "Expires in 1 minute"

## MODIFIED Requirements

### Requirement: The Overview's tiles

`/overview` SHALL show four tiles from the summary, for today from local midnight to one `now` the tiles share: decisions, every checked call with observations included, with the change from yesterday's local midnight to the same time of day yesterday; blocked decisions; approvals waiting, with the oldest one's age; and AI in use, the sum of apps, agents and vendor agents. The subtitle SHALL name the organisation when the deployment has one. The tiles SHALL take a new `now` when the screen opens, when the window regains focus, at each refresh while screens refresh, and when refresh resumes after idle, by the same rule: a later minute takes a new reading, and the same minute asks both spans again.

#### Scenario: the tiles (unit test)

- **WHEN** an admin opens `/overview` at 13:59:30, the summary from today's midnight to 14:00 answers `decisions.all: 30`, `decisions.blocked: 2`, `approvalsWaiting: 1` and AI in use of 3 apps, 2 agents and 1 vendor agent, and yesterday's midnight to 14:00 answers `decisions.all: 24`
- **THEN** the tiles read 30 with "+25% vs yesterday", 2 blocked, 1 waiting, and 6 AI in use

#### Scenario: the spans stay equal (unit test)

- **WHEN** the tiles have rendered at 13:59:30, the clock moves to 16:00 without the window losing focus and before the next refresh, and the summary is invalidated
- **THEN** the console asks each span once more with the same `from` and `to`, both ending at 14:00, and makes no other summary request

#### Scenario: a new `now` on focus (unit test)

- **WHEN** the tiles have rendered at 13:59:30, and the window regains focus at 15:59:30
- **THEN** both spans are asked again ending at 16:00, today's and yesterday's, and no summary request ends at 14:00

#### Scenario: a focus in the same minute (unit test)

- **WHEN** the tiles have rendered at 14:00:10, and the window regains focus at 14:00:50
- **THEN** both spans are asked again, ending at 14:01

#### Scenario: a new `now` on refresh (unit test)

- **WHEN** the tiles have rendered at 13:59:55, the window stays visible and in use, and the refresh runs at 14:00:05
- **THEN** both spans are asked again ending at 14:01, today's and yesterday's

#### Scenario: no new `now` while idle (unit test)

- **WHEN** the tiles have rendered, and the window stays visible with no input for 20 minutes
- **THEN** the console makes no summary request from minute 15 on

#### Scenario: a new `now` on resume (unit test)

- **WHEN** the tiles have rendered at 14:00:10, refresh pauses at 14:15:10 with no input, and a key is pressed at 14:20:30
- **THEN** both spans are asked again at once, ending at 14:21, with no wait for the next refresh

#### Scenario: a call earlier in the minute counts (unit test)

- **WHEN** an admin opens `/overview` at 14:00:50
- **THEN** both spans end at 14:01, so a call decided at 14:00:30 is in today's

#### Scenario: just after midnight (unit test)

- **WHEN** an admin opens `/overview` at 00:00:30
- **THEN** today's span is 00:00 to 00:01 and yesterday's is yesterday's 00:00 to 00:01, and the tiles show no error

#### Scenario: just before midnight (unit test)

- **WHEN** an admin opens `/overview` at 23:59:30
- **THEN** today's span is 00:00 to the next midnight and yesterday's is yesterday's 00:00 to today's 00:00, and the tiles show no error

#### Scenario: nothing yesterday (unit test)

- **WHEN** yesterday's span answers `decisions.all: 0`
- **THEN** the decisions tile shows today's count and no change line

#### Scenario: the subtitle (unit test)

- **WHEN** the deployment answers `organisationName: "Northwind Housing Agency"`
- **THEN** the subtitle names Northwind Housing Agency, and with no name, or a failed request, there's no subtitle and no error

#### Scenario: an approver opens the Overview (unit test)

- **WHEN** a session whose only role is `approver` opens `/overview`
- **THEN** the screen shows one denied state, "The Overview needs the admin or auditor role.", and makes no request to `/api/v1/summary`, `/decisions`, `/approvals`, `/policies` or `/evidence-packs`
