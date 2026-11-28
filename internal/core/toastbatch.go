package core

import (
	"context"
	"fmt"
	"strings"
	"sync"
)

// ToastBatch combines the routine plays of one poll into a single toast. It is
// for Windows, which shows one notification banner at a time and queues the
// rest for about five seconds each, so a burst of plays would trail the game.
//
// Urgent and game-ending events go to Sink at once, on their own. Other events
// are held, and Send reports them delivered; EndPoll then sends a single held
// event as it is, or several as one combined event (CombineToasts).
type ToastBatch struct {
	Sink Sink

	mu   sync.Mutex
	held []Event
}

// Send delivers e now if it is urgent or ends the game, and holds it
// otherwise.
func (b *ToastBatch) Send(ctx context.Context, e Event) error {
	if e.Urgent || e.Ending {
		return b.Sink.Send(ctx, e)
	}
	b.mu.Lock()
	b.held = append(b.held, e)
	b.mu.Unlock()
	return nil
}

// EndPoll sends what Send held back.
func (b *ToastBatch) EndPoll(ctx context.Context) error {
	b.mu.Lock()
	held := b.held
	b.held = nil
	b.mu.Unlock()
	switch len(held) {
	case 0:
		return nil
	case 1:
		return b.Sink.Send(ctx, held[0])
	}
	return b.Sink.Send(ctx, CombineToasts(held))
}

// CombineToasts is one event for several plays, given oldest first. It takes
// the newest play's game details (score, clock, possession, page), so the
// title is that play's; the body is "N plays" and then each play's toast text,
// newest first, one to a line.
func CombineToasts(es []Event) Event {
	c := es[len(es)-1]
	lines := []string{fmt.Sprintf("%d plays", len(es))}
	for i := len(es) - 1; i >= 0; i-- {
		lines = append(lines, toastBody(es[i]))
	}
	c.PlayID = ""
	c.Body = strings.Join(lines, "\n")
	c.Display, c.Batter, c.PlayText = "", "", ""
	return c
}

var _ Sink = (*ToastBatch)(nil)
var _ PollEnder = (*ToastBatch)(nil)
