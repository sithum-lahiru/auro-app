package approvals

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// notifierLock is the session-level advisory lock that one notifier holds at a
// time, across all replicas. Its value only has to be Auro's own.
const notifierLock int64 = 0x4155524f_4e4f5449 // "AURONOTI"

// How long a card or a notice waits after a failed send: from firstRetry,
// doubling to at most lastRetry, until it's sent, its approval closes, or for a
// notice, its window ends (design.md).
const (
	firstRetry = 3 * time.Second
	lastRetry  = 5 * time.Minute
	sendWithin = 10 * time.Second
	stalledAt  = time.Minute
	// stepWithin is how long each database step of a tick has: the lock's
	// check, Expire, Claim, each Sent, DueNotices and each Told. A hung query
	// then ends the tick, rather than holding the lock and stopping expiry on
	// every replica.
	stepWithin = 10 * time.Second
	// lastTry is how long before a notice's window closes its last try is held,
	// when its backoff would land after that. A message that late still says
	// "within a minute", so the person can ask again (AURO-184).
	lastTry = time.Minute
	// updatesWithin is how long the update pass starts updates for, from its
	// start, by the Service's clock. The updates come last and only change how
	// a card looks, so a slow bot can't hold the next tick's expiry, cards and
	// notices for long (AURO-218).
	updatesWithin = 3 * time.Second
	// cardsWithin is how long the card pass starts sends for, from its start,
	// by the Service's clock. A card asks for a decision, so it gets longer
	// than an update, but a hung bot still can't hold expiry and the notices
	// for more than about 30 seconds a tick: this, plus one send's sendWithin
	// (AURO-254).
	cardsWithin = 20 * time.Second
)

// Notifier expires approvals, sends cards, and tells the people approvals
// acted for once they're decided, on one replica at a time. It also updates
// each delivered card once its approval closes (AURO-193).
type Notifier struct {
	Service *Service
	Pool    *pgxpool.Pool // for the lock's own connection
	Sender  Sender        // nil: no notification rows, and no cards sent
	Teller  Teller        // nil: no notices sent (AURO-163)
	Updater Updater       // nil: no card is updated (AURO-193)
	Every   time.Duration // 3 s in the registry
	Logger  *slog.Logger
	// PublicURL is the console's origin, AURO_PUBLIC_URL, such as
	// https://auro.example.org. Each card's inboxUrl is PublicURL + "/approvals".
	// Empty is allowed, and cards then carry "/approvals". Neither Once nor
	// Run checks it. The registry always sets it, because its config won't
	// start without AURO_PUBLIC_URL.
	PublicURL string

	mu sync.Mutex // one tick at a time, and the fields below it
	// conn holds the lock. It's taken out of Pool once the lock is held, so the
	// pool never waits on it, and closing it releases the lock on the server.
	conn      *pgx.Conn
	retry     map[uuid.UUID]backoff // the cards' waits, by notification id
	toldRetry map[uuid.UUID]backoff // the notices' waits, by notice id

	updateRetry map[uuid.UUID]backoff // the updates' waits, by notification id (AURO-193)

	// lastTick is when the last tick attempt finished, in Unix nanoseconds by
	// the Service's clock. It's apart from mu, so Watch never waits on a tick.
	lastTick atomic.Int64

	// after is how Run and Watch wait. nil means time.After. Only this
	// package's tests set it, to move time by hand.
	after func(time.Duration) <-chan time.Time
	// within replaces stepWithin when it isn't zero. Only this package's
	// tests set it.
	within time.Duration
}

// backoff is when a card or a notice that failed may be sent again, and how
// long it waited.
type backoff struct {
	next time.Time
	wait time.Duration
}

// Run ticks every n.Every until ctx ends. A replica ticks only while it holds
// the session-level advisory lock on a connection of its own. It takes the lock
// on its first tick that can, keeps it for as long as it runs, checks the
// connection before each tick, and gives it up when the connection fails.
// A tick recovers from a panic and logs it.
func (n *Notifier) Run(ctx context.Context) error {
	every := n.Every
	if every <= 0 {
		every = 3 * time.Second
	}
	defer n.release()
	for {
		_, _ = n.Once(ctx) // each failure is logged where it happens
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-n.wait(every):
		}
	}
}

// Once takes the lock if it can, then runs one tick: Expire, then, with a
// Sender, Claim and each card due a send, then, with a Teller, each notice
// due, then, with an Updater, each card's update due, in turn. It reports
// whether this Notifier held the lock. Tests drive the notifier through it.
func (n *Notifier) Once(ctx context.Context) (held bool, err error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	defer func() { n.lastTick.Store(n.Service.now().UnixNano()) }()

	held, err = n.lock(ctx)
	if err != nil {
		// A tick that starts after its context has ended isn't a failure: Run
		// is stopping, and release gives the lock up (AURO-184).
		if ctx.Err() == nil {
			n.log().Error("approvals.tick_failed", "error_kind", "lock")
		}
		return false, err
	}
	if !held {
		return false, nil
	}
	return true, n.tick(ctx)
}

// LastTick is when the last tick attempt finished, whether it held the lock,
// failed or succeeded. It's the zero time before the first.
func (n *Notifier) LastTick() time.Time {
	ns := n.lastTick.Load()
	if ns == 0 {
		return time.Time{}
	}
	return time.Unix(0, ns).UTC()
}

// Watch runs until ctx ends, apart from Run, so it outlives a hung tick.
// Each minute that LastTick is over 60 seconds old, it logs one
// approvals.notifier_stalled line. Before the first tick, it counts from when
// it started.
func (n *Notifier) Watch(ctx context.Context) {
	started := n.Service.now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-n.wait(stalledAt):
		}
		last := n.LastTick()
		if last.IsZero() {
			last = started
		}
		if n.Service.now().Sub(last) > stalledAt {
			n.log().Warn("approvals.notifier_stalled", "since", last)
		}
	}
}

// tick is one round of work, under the lock: expire, then the cards with a
// Sender, then the notices with a Teller. A failed Expire ends the tick, as
// the database or a lock on approvals.approval is in the way of both. A failed
// card pass doesn't stop the notices, which don't read
// approvals.notification, and the tick returns the first error it met
// (AURO-163). The updates, with an Updater, go last, even after a failed pass:
// they only change how a card looks (AURO-193). Each pass recovers from its
// own panic, so a panic ends only that pass, and a panic in Expire ends the
// tick, as its failure does. A panic's value is neither logged nor returned
// (AURO-184, ADR-022).
func (n *Notifier) tick(ctx context.Context) (err error) {
	defer func() {
		if r := recover(); r != nil {
			n.log().Error("approvals.tick_failed", "error_kind", "panic")
			err = errors.New("approvals: a tick panicked")
		}
	}()
	stepCtx, cancel := n.step(ctx)
	expired, err := n.Service.Expire(stepCtx)
	cancel()
	if err != nil {
		n.log().Error("approvals.tick_failed", "error_kind", "expire")
		return err
	}
	if expired > 0 {
		n.log().Info("approvals.expired", "count", expired)
	}
	var first error
	if n.Sender != nil {
		first = n.pass(ctx, "cards", n.cards)
	}
	if n.Teller != nil && ctx.Err() == nil {
		if err := n.pass(ctx, "notices", n.notices); first == nil {
			first = err
		}
	}
	if n.Updater != nil && ctx.Err() == nil {
		if err := n.pass(ctx, "updates", n.updates); first == nil {
			first = err
		}
	}
	return first
}

// pass runs one of a tick's passes, and turns a panic in it into an error,
// logged as approvals.tick_failed with error_kind panic and the pass's name,
// so the passes after it still run (AURO-184).
func (n *Notifier) pass(ctx context.Context, name string, run func(context.Context) error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			n.log().Error("approvals.tick_failed", "error_kind", "panic", "pass", name)
			err = fmt.Errorf("approvals: the %s pass panicked", name)
		}
	}()
	return run(ctx)
}

// errPanicked is a send that panicked. It backs off as a failed send does.
var errPanicked = errors.New("approvals: the send panicked")

// recovered calls one send, and turns a panic in it into errPanicked, so one
// item that always panics can't stop the items after it in its pass (AURO-184).
func recovered(send func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = errPanicked
		}
	}()
	return send()
}

// cards claims and sends every card due on the Sender's channel, until
// cardsWithin has passed since the pass began. Its first Send call always
// starts, and a card skipped for its backoff makes no call, so a slow Claim
// can't stop every send. The rest stay due for the next tick, oldest request
// first, with no backoff, and one approvals.cards_deferred line counts them
// (AURO-254).
func (n *Notifier) cards(ctx context.Context) error {
	deadline := passDeadline{start: n.Service.now(), within: cardsWithin}
	stepCtx, cancel := n.step(ctx)
	cards, err := n.Service.Claim(stepCtx, n.Sender.Channel())
	cancel()
	if err != nil {
		n.log().Error("approvals.tick_failed", "error_kind", "claim")
		return err
	}
	// Only the cards still due are remembered, so a closed approval's backoff
	// doesn't stay in memory.
	retry := make(map[uuid.UUID]backoff, len(cards))
	for _, c := range cards {
		if b, ok := n.retry[c.NotificationID]; ok {
			retry[c.NotificationID] = b
		}
	}
	n.retry = retry
	for i, c := range cards {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if deadline.reached(n.Service.now()) {
			n.log().Info("approvals.cards_deferred", "count", len(cards)-i)
			return nil
		}
		if n.send(ctx, c) {
			deadline.called = true
		}
	}
	return nil
}

// notices sends every notice still due on the Teller's channel (AURO-163).
// A Teller with no channel sends nothing, as Claim refuses one for cards.
func (n *Notifier) notices(ctx context.Context) error {
	if n.Teller.Channel() == "" {
		n.log().Error("approvals.tick_failed", "error_kind", "channel")
		return errors.New("approvals: notices: no channel")
	}
	stepCtx, cancel := n.step(ctx)
	due, err := n.Service.DueNotices(stepCtx)
	cancel()
	if err != nil {
		n.log().Error("approvals.tick_failed", "error_kind", "notices")
		return err
	}
	// The notices keep a backoff of their own, rebuilt the same way, so one
	// pass can't forget the other's waits.
	retry := make(map[uuid.UUID]backoff, len(due))
	for _, d := range due {
		if b, ok := n.toldRetry[d.NoticeID]; ok {
			retry[d.NoticeID] = b
		}
	}
	n.toldRetry = retry
	for _, d := range due {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		n.tell(ctx, d)
	}
	return nil
}

// updates sends every card's update due on the Updater's channel (AURO-193),
// until updatesWithin has passed since the pass began. Its first UpdateCard
// call always starts, and a card skipped for its backoff makes no call, so a
// slow read can't stop every update. The rest stay due for the next tick, with
// no backoff, and one approvals.updates_deferred line counts them (AURO-218).
func (n *Notifier) updates(ctx context.Context) error {
	deadline := passDeadline{start: n.Service.now(), within: updatesWithin}
	stepCtx, cancel := n.step(ctx)
	due, err := n.Service.DueUpdates(stepCtx, n.Updater.Channel())
	cancel()
	if err != nil {
		n.log().Error("approvals.tick_failed", "error_kind", "updates")
		return err
	}
	// The updates keep a backoff of their own, rebuilt the same way, so a card
	// past UpdateWithin or already updated doesn't stay in memory.
	retry := make(map[uuid.UUID]backoff, len(due))
	for _, u := range due {
		if b, ok := n.updateRetry[u.NotificationID]; ok {
			retry[u.NotificationID] = b
		}
	}
	n.updateRetry = retry
	for i, u := range due {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if deadline.reached(n.Service.now()) {
			n.log().Info("approvals.updates_deferred", "count", len(due)-i)
			return nil
		}
		if n.update(ctx, u) {
			deadline.called = true
		}
	}
	return nil
}

// passDeadline is when a pass stops starting sends: once within has passed
// since start, by the Service's clock, but only after the pass's first call.
// A card or update skipped for its backoff makes no call, so a slow read can't
// stop every send (AURO-184, AURO-254).
type passDeadline struct {
	start  time.Time
	within time.Duration // cardsWithin or updatesWithin
	called bool          // the pass has called its channel at least once
}

// reached reports whether the pass starts no more sends at now.
func (d *passDeadline) reached(now time.Time) bool {
	return d.called && now.Sub(d.start) >= d.within
}

// send sends one card if it's due, and records the answer. A failed send
// waits longer each time, and never logs the body or the error's text. It
// reports whether it called the Sender, as update does for the Updater: a send
// that panics counts, and a card skipped for its backoff doesn't.
func (n *Notifier) send(ctx context.Context, c Card) (called bool) {
	now := n.Service.now()
	if b, ok := n.retry[c.NotificationID]; ok && now.Before(b.next) {
		return false
	}
	c.InboxURL = n.PublicURL + "/approvals"
	sendCtx, cancel := context.WithTimeout(ctx, sendWithin)
	var delivered bool
	var refs map[string]string
	err := recovered(func() (err error) {
		delivered, refs, err = n.Sender.Send(sendCtx, c)
		return err
	})
	cancel()
	if err != nil {
		b := nextTry(n.retry, c.NotificationID, now)
		n.retry[c.NotificationID] = b
		n.log().Warn("approvals.notify_failed", failure("notification_id", c.NotificationID, b, now, err)...)
		return true
	}
	delete(n.retry, c.NotificationID)
	stepCtx, cancel := n.step(ctx)
	err = n.Service.Sent(stepCtx, c.NotificationID, delivered, refs)
	cancel()
	if err != nil {
		n.log().Error("approvals.tick_failed", "error_kind", "sent")
		return true
	}
	n.log().Info("approvals.notified", "notification_id", c.NotificationID, "delivered", delivered)
	return true
}

// tell sends one notice if it's due, and records the answer, with the same
// backoff and logging rules as a card. It never logs the recipient or the
// notice's body.
func (n *Notifier) tell(ctx context.Context, d Notice) {
	now := n.Service.now()
	if b, ok := n.toldRetry[d.NoticeID]; ok && now.Before(b.next) {
		return
	}
	// The window is read once for the whole pass, so a slow DueNotices read or
	// slow sends before this one can carry the clock past it. Past the window,
	// asking again no longer works, so the notice stays unsent (design.md,
	// decision 2).
	if !now.Before(d.DecidedAt.Add(RetryWindow)) {
		return
	}
	sendCtx, cancel := context.WithTimeout(ctx, sendWithin)
	var delivered bool
	var refs map[string]string
	err := recovered(func() (err error) {
		delivered, refs, err = n.Teller.Tell(sendCtx, d)
		return err
	})
	cancel()
	if err != nil {
		b := nextTry(n.toldRetry, d.NoticeID, now)
		// A try the backoff would put after the last minute of the window is
		// held at that minute, once: the wait isn't changed, so if that try
		// fails too, the next is due after the window (AURO-184, decision 5).
		if last := d.DecidedAt.Add(RetryWindow - lastTry); now.Before(last) && b.next.After(last) {
			b.next = last
		}
		n.toldRetry[d.NoticeID] = b
		n.log().Warn("approvals.tell_failed", failure("notice_id", d.NoticeID, b, now, err)...)
		return
	}
	delete(n.toldRetry, d.NoticeID)
	stepCtx, cancel := n.step(ctx)
	err = n.Service.Told(stepCtx, d.NoticeID, n.Teller.Channel(), delivered, refs)
	cancel()
	if err != nil {
		n.log().Error("approvals.tick_failed", "error_kind", "told", "notice_id", d.NoticeID)
		return
	}
	n.log().Info("approvals.told", "notice_id", d.NoticeID, "approval_id", d.ApprovalID, "delivered", delivered)
}

// update sends one card's update if it's due, and records the answer, with the
// same backoff and logging rules as a card. A card the channel can no longer
// change, delivered false, is recorded too, so it isn't sent again. It reports
// whether it called the Updater.
func (n *Notifier) update(ctx context.Context, u CardUpdate) (called bool) {
	now := n.Service.now()
	if b, ok := n.updateRetry[u.NotificationID]; ok && now.Before(b.next) {
		return false
	}
	// DueUpdates reads the window once for the whole pass, so slow sends before
	// this one can carry the clock past it. Past it, the card stays as it is.
	if !now.Before(u.ClosedAt.Add(UpdateWithin)) {
		return false
	}
	sendCtx, cancel := context.WithTimeout(ctx, sendWithin)
	var delivered bool
	err := recovered(func() (err error) {
		delivered, err = n.Updater.UpdateCard(sendCtx, u)
		return err
	})
	cancel()
	if err != nil {
		b := nextTry(n.updateRetry, u.NotificationID, now)
		n.updateRetry[u.NotificationID] = b
		n.log().Warn("approvals.update_failed", failure("notification_id", u.NotificationID, b, now, err)...)
		return true
	}
	delete(n.updateRetry, u.NotificationID)
	stepCtx, cancel := n.step(ctx)
	err = n.Service.UpdateSent(stepCtx, u.NotificationID)
	cancel()
	if err != nil {
		n.log().Error("approvals.tick_failed", "error_kind", "update_sent", "notification_id", u.NotificationID)
		return true
	}
	n.log().Info("approvals.card_updated", "notification_id", u.NotificationID, "approval_id", u.ApprovalID, "delivered", delivered)
	return true
}

// nextTry is the backoff once a send for id fails at now: firstRetry, then
// twice the last wait, to at most lastRetry.
func nextTry(retry map[uuid.UUID]backoff, id uuid.UUID, now time.Time) backoff {
	wait := firstRetry
	if b, ok := retry[id]; ok {
		wait = min(b.wait*2, lastRetry)
	}
	return backoff{next: now.Add(wait), wait: wait}
}

// failure is a failed send's log attributes: the id, the time from now to the
// next try to the second, and the channel's status or a kind, never the error's
// text. The time to the next try is the wait, except for a notice's held last
// try, which is measured to a minute before its window closes.
func failure(key string, id uuid.UUID, b backoff, now time.Time, err error) []any {
	attrs := []any{key, id, "retry_in", b.next.Sub(now).Round(time.Second).String()}
	var status *StatusError
	switch {
	case errors.As(err, &status):
		attrs = append(attrs, "status", status.Status)
	case errors.Is(err, ErrBadAnswer):
		attrs = append(attrs, "error_kind", "bad_answer")
	case errors.Is(err, errPanicked):
		attrs = append(attrs, "error_kind", "panic")
	case errors.Is(err, context.DeadlineExceeded):
		attrs = append(attrs, "error_kind", "timeout")
	default:
		attrs = append(attrs, "error_kind", "unreachable")
	}
	return attrs
}

// lock is whether this Notifier holds the lock, taking it if no one does, all
// within one step. A held lock's connection is checked first, and given up if
// the check fails, which releases the lock on the server too. When the check
// fails only because ctx has ended, the connection is kept, so release can
// unlock it at once rather than leave the server to free the lock when the
// session ends (AURO-184). A check that runs out its step still gives it up.
func (n *Notifier) lock(ctx context.Context) (bool, error) {
	stepCtx, cancel := n.step(ctx)
	defer cancel()
	if n.conn != nil {
		err := n.conn.Ping(stepCtx)
		if err == nil {
			return true, nil
		}
		if ctx.Err() != nil {
			return false, fmt.Errorf("approvals: check the lock: %w", ctx.Err())
		}
		_ = n.conn.Close(context.Background())
		n.conn = nil
		n.log().Warn("approvals.notifier_lock", "held", false)
	}
	conn, err := n.Pool.Acquire(stepCtx)
	if err != nil {
		return false, fmt.Errorf("approvals: the lock's connection: %w", err)
	}
	var got bool
	if err := conn.QueryRow(stepCtx, `SELECT pg_try_advisory_lock($1)`, notifierLock).Scan(&got); err != nil {
		conn.Release()
		return false, fmt.Errorf("approvals: take the lock: %w", err)
	}
	if !got {
		conn.Release()
		return false, nil
	}
	n.conn = conn.Hijack()
	n.log().Info("approvals.notifier_lock", "held", true)
	return true, nil
}

// release gives the lock up, so another replica can take it at once.
func (n *Notifier) release() {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.conn == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// Closing the session releases its locks, so the unlock is only manners.
	_, _ = n.conn.Exec(ctx, `SELECT pg_advisory_unlock($1)`, notifierLock)
	_ = n.conn.Close(ctx)
	n.conn = nil
	n.log().Info("approvals.notifier_lock", "held", false)
}

// step is ctx bounded by stepWithin, for one database step of a tick.
func (n *Notifier) step(ctx context.Context) (context.Context, context.CancelFunc) {
	d := n.within
	if d == 0 {
		d = stepWithin
	}
	return context.WithTimeout(ctx, d)
}

func (n *Notifier) wait(d time.Duration) <-chan time.Time {
	if n.after != nil {
		return n.after(d)
	}
	return time.After(d)
}

func (n *Notifier) log() *slog.Logger {
	if n.Logger == nil {
		return slog.Default()
	}
	return n.Logger
}
