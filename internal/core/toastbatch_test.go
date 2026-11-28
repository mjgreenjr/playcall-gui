package core

import (
	"context"
	"strings"
	"testing"

	"playcall/internal/espn"
)

func TestToastBatchCombinesAPoll(t *testing.T) {
	sink := &fakeSink{}
	b := &ToastBatch{Sink: sink}
	ctx := context.Background()
	for i, body := range []string{"first", "second", "third"} {
		e := Event{GameID: "9", PlayID: string(rune('1' + i)), Title: "ATL 0 · Q1 · NO " + string(rune('0'+i)),
			Body: body, URL: "https://x/9", Sport: "nfl"}
		if i == 1 {
			e.Display, e.Batter = "second (ATL)", "Batter"
		}
		if err := b.Send(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	if len(sink.events) != 0 {
		t.Fatalf("sent before the end of the poll: %v", sink.events)
	}
	if err := b.EndPoll(ctx); err != nil {
		t.Fatal(err)
	}
	if len(sink.events) != 1 {
		t.Fatalf("sent %d events", len(sink.events))
	}
	got := sink.events[0]
	if got.Title != "ATL 0 · Q1 · NO 2" || got.URL != "https://x/9" || got.PlayID != "" {
		t.Errorf("game details: %+v", got)
	}
	if want := "3 plays\nthird\nsecond (ATL) · Batter\nfirst"; got.Body != want || toastBody(got) != want {
		t.Errorf("body %q, want %q", got.Body, want)
	}
	// The next poll starts empty.
	if err := b.EndPoll(ctx); err != nil || len(sink.events) != 1 {
		t.Errorf("second EndPoll sent again: %v, %v", sink.events, err)
	}
}

func TestToastBatchSinglePlayIsUnchanged(t *testing.T) {
	sink := &fakeSink{}
	b := &ToastBatch{Sink: sink}
	e := Event{PlayID: "1", Title: "T", Body: "rush for 2", Batter: "B"}
	b.Send(context.Background(), e)
	if err := b.EndPoll(context.Background()); err != nil || len(sink.events) != 1 || sink.events[0] != e {
		t.Errorf("got %+v, %v", sink.events, err)
	}
}

func TestToastBatchUrgentAndEndingGoAtOnce(t *testing.T) {
	sink := &fakeSink{}
	b := &ToastBatch{Sink: sink}
	ctx := context.Background()
	b.Send(ctx, Event{PlayID: "1", Body: "rush"})
	b.Send(ctx, Event{PlayID: "2", Body: "TOUCHDOWN", Urgent: true})
	b.Send(ctx, Event{PlayID: "3", Body: "End of Game", Ending: true})
	if len(sink.events) != 2 || sink.events[0].PlayID != "2" || sink.events[1].PlayID != "3" {
		t.Fatalf("at once: %+v", sink.events)
	}
	b.EndPoll(ctx)
	if len(sink.events) != 3 || sink.events[2].Body != "rush" {
		t.Errorf("held: %+v", sink.events)
	}
}

func TestToastBatchFailureIsReturnedByEndPoll(t *testing.T) {
	sink := &fakeSink{failures: map[int]bool{0: true}}
	b := &ToastBatch{Sink: sink}
	b.Send(context.Background(), Event{PlayID: "1"})
	b.Send(context.Background(), Event{PlayID: "2"})
	if err := b.EndPoll(context.Background()); err == nil {
		t.Error("want the sink's error")
	}
}

// pollEndSink records Send and EndPoll calls in order.
type pollEndSink struct{ calls []string }

func (s *pollEndSink) Send(_ context.Context, e Event) error {
	s.calls = append(s.calls, e.Kind)
	return nil
}

func (s *pollEndSink) EndPoll(context.Context) error {
	s.calls = append(s.calls, "end")
	return nil
}

func TestPollerEndsEachPoll(t *testing.T) {
	data := loadFixture(t, "playbyplay_multi_plays.json")
	sink := &pollEndSink{}
	poller, err := NewPoller(&State{GameID: "999", Sport: "nfl"}, sink, func(context.Context) (espn.Data, error) { return data, nil })
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if _, err := poller.Poll(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	// The first poll announces the newest play; the second has nothing new.
	if want := []string{KindPlay, "end", "end"}; strings.Join(sink.calls, ",") != strings.Join(want, ",") {
		t.Errorf("calls %v, want %v", sink.calls, want)
	}
}
