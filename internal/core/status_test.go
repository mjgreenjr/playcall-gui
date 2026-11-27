package core

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"playcall/internal/espn"
)

type recordSink struct {
	mu     sync.Mutex
	events []Event
}

func (r *recordSink) Send(_ context.Context, e Event) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, e)
	return nil
}

// A GUI drives the same Poller and Loop as the CLI, with its own sinks and a
// context, and no state file.
func TestLoopWithCustomSinks(t *testing.T) {
	data := loadFixture(t, "playbyplay_mlb_multi_plays.json")
	events := &recordSink{}
	var statuses []GameStatus
	state := &State{GameID: "401908015", Sport: "mlb"}
	poller, err := NewPoller(state, events, func(context.Context) (espn.Data, error) { return data, nil })
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 10, 9, 21, 0, 0, 0, time.UTC)
	poller.Now = func() time.Time { return now }
	poller.StatusSink = StatusFunc(func(s GameStatus) { statuses = append(statuses, s) })

	finished := false
	loop := &Loop{
		Poll:       poller.Poll,
		GameID:     state.GameID,
		Interval:   5 * time.Second,
		Sleep:      func(context.Context, time.Duration) error { return nil },
		OnFinished: func() { finished = true },
	}
	if err := loop.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !finished {
		t.Fatal("loop did not finish a final game")
	}
	if len(events.events) < 2 || events.events[len(events.events)-1].Kind != KindFinal {
		t.Fatalf("events: %+v", events.events)
	}
	if len(statuses) == 0 {
		t.Fatal("no status published")
	}
	s := statuses[len(statuses)-1]
	if !s.Final || s.State != "post" || s.Away.Abbr != "LAD" || s.Home.Abbr != "ATL" ||
		s.Away.Score != "3" || s.Home.Score != "1" || s.Series != "LAD 2-1" || !s.UpdatedAt.Equal(now) {
		t.Errorf("status: %+v", s)
	}
}

func TestLoopStopsOnCancelWithStatus(t *testing.T) {
	data := loadFixture(t, "playbyplay_multi_plays.json") // live NFL game
	state := &State{GameID: "999", Sport: "nfl"}
	poller, err := NewPoller(state, &recordSink{}, func(context.Context) (espn.Data, error) { return data, nil })
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	polls := 0
	loop := &Loop{
		Poll:     func(c context.Context) (Outcome, error) { polls++; return poller.Poll(c) },
		GameID:   "999",
		Interval: 5 * time.Second,
		Sleep: func(c context.Context, _ time.Duration) error {
			if polls >= 3 {
				cancel()
			}
			return c.Err()
		},
	}
	if err := loop.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if polls != 3 {
		t.Errorf("polls = %d, want 3", polls)
	}
}

func TestStatusHalftime(t *testing.T) {
	data := loadFixture(t, "playbyplay_multi_plays.json")
	status := espn.Status(data)
	typ := espn.Map(status["type"])
	typ["name"] = "STATUS_HALFTIME"
	typ["shortDetail"] = "Halftime"
	var got GameStatus
	poller, err := NewPoller(&State{GameID: "999", Sport: "nfl"}, &recordSink{}, func(context.Context) (espn.Data, error) { return data, nil })
	if err != nil {
		t.Fatal(err)
	}
	poller.StatusSink = StatusFunc(func(s GameStatus) { got = s })
	if _, err := poller.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !got.Halftime || got.Final || got.Detail != "Halftime" {
		t.Errorf("status: %+v", got)
	}
}

func TestPossession(t *testing.T) {
	// football: the fixture's drives-shaped feed, last play's end team.
	data := loadFixture(t, "playbyplay_multi_plays.json")
	status := espn.Status(data)
	typ := espn.Map(status["type"])
	typ["state"] = "in"
	typ["name"] = "STATUS_IN_PROGRESS"
	feed := func(d espn.Data, finished bool) *Feed {
		return &Feed{Data: d, Plays: espn.ExtractPlays(d), Finished: finished}
	}
	home, away := espn.Teams(espn.Competition(data))
	last := espn.ExtractPlays(data)
	lastPlay := last[len(last)-1]

	setTeam := func(id string) {
		lastPlay["end"] = map[string]any{"team": map[string]any{"id": id}}
	}
	setTeam(espn.Str(away["id"]))
	if got := possession("nfl", feed(data, false)); got != "away" {
		t.Errorf("away ball: %q", got)
	}
	setTeam(espn.Str(home["id"]))
	if got := possession("cfb", feed(data, false)); got != "home" {
		t.Errorf("home ball: %q", got)
	}
	delete(lastPlay, "end")
	lastPlay["start"] = map[string]any{"team": map[string]any{"id": espn.Str(away["id"])}}
	if got := possession("nfl", feed(data, false)); got != "away" {
		t.Errorf("falls back to start team: %q", got)
	}
	setTeam("12345")
	if got := possession("nfl", feed(data, false)); got != "" {
		t.Errorf("unknown team: %q", got)
	}
	setTeam(espn.Str(home["id"]))
	if got := possession("nba", feed(data, false)); got != "" {
		t.Errorf("basketball has no marker: %q", got)
	}
	if got := possession("nfl", feed(data, true)); got != "" {
		t.Errorf("final: %q", got)
	}
	typ["name"] = "STATUS_HALFTIME"
	if got := possession("nfl", feed(data, false)); got != "" {
		t.Errorf("halftime: %q", got)
	}
	typ["name"] = "STATUS_IN_PROGRESS"
	typ["state"] = "pre"
	if got := possession("nfl", feed(data, false)); got != "" {
		t.Errorf("pregame: %q", got)
	}

	// baseball has no ball marker: the half inning already says who bats, and
	// the ball would read as the pitching side.
	typ["state"] = "in"
	for detail, want := range map[string]string{
		"Top 6th": "", "Bot 7th": "", "Bottom 7th": "", "Mid 4th": "", "End 9th": "", "": "",
	} {
		typ["shortDetail"] = detail
		if got := possession("mlb", feed(data, false)); got != want {
			t.Errorf("mlb %q: got %q, want %q", detail, got, want)
		}
	}
}

func TestSituation(t *testing.T) {
	data := loadFixture(t, "playbyplay_multi_plays.json")
	typ := espn.Map(espn.Status(data)["type"])
	typ["state"] = "in"
	typ["name"] = "STATUS_IN_PROGRESS"
	plays := espn.ExtractPlays(data)
	last := plays[len(plays)-1]
	feed := func(finished bool) *Feed { return &Feed{Data: data, Plays: plays, Finished: finished} }

	last["end"] = map[string]any{"downDistanceText": "1st & 10 at NO 25", "shortDownDistanceText": "1st & 10"}
	if got := situation("nfl", feed(false)); got != "1st & 10 at NO 25" {
		t.Errorf("full text: %q", got)
	}
	last["end"] = map[string]any{"shortDownDistanceText": "2nd & Goal"}
	if got := situation("cfb", feed(false)); got != "2nd & Goal" {
		t.Errorf("short fallback: %q", got)
	}
	last["end"] = map[string]any{"team": map[string]any{"id": "1"}}
	if got := situation("nfl", feed(false)); got != "" {
		t.Errorf("no text: %q", got)
	}
	// A timeout shows the situation after the play before it, not its own
	// start (stale after a punt); a score does not leave one.
	before := plays[len(plays)-2]
	before["type"] = map[string]any{"text": "Punt"}
	before["end"] = map[string]any{"downDistanceText": "1st & 10 at ISU 3"}
	last["type"] = map[string]any{"text": "Timeout"}
	last["start"] = map[string]any{"downDistanceText": "4th & 2 at ISU 43"}
	last["end"] = map[string]any{"team": map[string]any{"id": "1"}}
	if got := situation("cfb", feed(false)); got != "1st & 10 at ISU 3" {
		t.Errorf("timeout after a punt: %q", got)
	}
	before["type"] = map[string]any{"text": "Passing Touchdown"}
	before["end"] = map[string]any{}
	if got := situation("cfb", feed(false)); got != "" {
		t.Errorf("timeout after a touchdown: %q", got)
	}
	last["type"] = map[string]any{"text": "Passing Touchdown"}
	if got := situation("cfb", feed(false)); got != "" {
		t.Errorf("touchdown should show no situation: %q", got)
	}

	// DEL @ MTSU, 2026-10-13: a 3-yard rush left 2nd & 7, and the End Period
	// row after it said 2nd & 10 (the header showed that one).
	before["type"] = map[string]any{"text": "Rush"}
	before["end"] = map[string]any{"shortDownDistanceText": "2nd & 7"}
	last["type"] = map[string]any{"text": "End Period"}
	last["end"] = map[string]any{"shortDownDistanceText": "2nd & 10"}
	if got := situation("cfb", feed(false)); got != "2nd & 7" {
		t.Errorf("end of the quarter: %q", got)
	}
	last["end"] = map[string]any{"downDistanceText": "1st & 10 at NO 25"}
	if got := situation("nba", feed(false)); got != "" {
		t.Errorf("basketball: %q", got)
	}
	if got := situation("nfl", feed(true)); got != "" {
		t.Errorf("final: %q", got)
	}
	typ["name"] = "STATUS_HALFTIME"
	if got := situation("nfl", feed(false)); got != "" {
		t.Errorf("halftime: %q", got)
	}
}

func TestStatusPeriodBreak(t *testing.T) {
	data := loadFixture(t, "playbyplay_multi_plays.json")
	typ := espn.Map(espn.Status(data)["type"])
	typ["name"] = "STATUS_END_PERIOD"
	typ["state"] = "in"
	typ["shortDetail"] = "End of 3rd"
	var got GameStatus
	poller, err := NewPoller(&State{GameID: "999", Sport: "nba"}, &recordSink{}, func(context.Context) (espn.Data, error) { return data, nil })
	if err != nil {
		t.Fatal(err)
	}
	poller.StatusSink = StatusFunc(func(s GameStatus) { got = s })
	if _, err := poller.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if !got.Break || got.Halftime || got.Final || got.Detail != "End of 3rd" {
		t.Errorf("status: %+v", got)
	}
}

func TestStatusCarriesTeamLogos(t *testing.T) {
	data := loadFixture(t, "playbyplay_mlb_multi_plays.json")
	var got GameStatus
	poller, err := NewPoller(&State{GameID: "401908015", Sport: "mlb"}, &recordSink{}, func(context.Context) (espn.Data, error) { return data, nil })
	if err != nil {
		t.Fatal(err)
	}
	poller.StatusSink = StatusFunc(func(s GameStatus) { got = s })
	if _, err := poller.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	for side, logo := range map[string]espn.Logo{"away": got.Away.Logo, "home": got.Home.Logo} {
		if !strings.HasPrefix(logo.Dark, "https://") || !strings.Contains(logo.Dark, "dark") ||
			!strings.HasPrefix(logo.Light, "https://") || strings.Contains(logo.Light, "dark") {
			t.Errorf("%s logo %+v", side, logo)
		}
	}
	if got.Away.Name != "Los Angeles Dodgers" || got.Home.Name != "Atlanta Braves" {
		t.Errorf("names %q / %q", got.Away.Name, got.Home.Name)
	}
	if got.Away.Logo == got.Home.Logo {
		t.Error("both sides have the same logo")
	}
}

// ESPN's status says "5th" for the first overtime; the header says "OT" like
// the plays do.
func TestStatusBasketballOvertimePeriod(t *testing.T) {
	cases := []struct {
		sport  string
		period int
		want   string
	}{
		{"nba", 4, "4th"}, {"nba", 5, "OT"}, {"wnba", 6, "2OT"},
		{"cbb", 2, "2nd"}, {"cbb", 3, "OT"},
	}
	for _, c := range cases {
		data := loadFixture(t, "playbyplay_nba_multi_plays.json")
		status := espn.Status(data)
		status["period"] = json.Number(strconv.Itoa(c.period))
		status["displayPeriod"] = "5th"
		var got GameStatus
		poller, err := NewPoller(&State{GameID: "999", Sport: c.sport}, &recordSink{}, func(context.Context) (espn.Data, error) { return data, nil })
		if err != nil {
			t.Fatal(err)
		}
		poller.StatusSink = StatusFunc(func(s GameStatus) { got = s })
		if _, err := poller.Poll(context.Background()); err != nil {
			t.Fatal(err)
		}
		if got.Period != c.want {
			t.Errorf("%s period %d: got %q, want %q", c.sport, c.period, got.Period, c.want)
		}
	}
}

func TestBasketballCounts(t *testing.T) {
	// The NBA fixture is live, 4th quarter: both teams at 5 fouls and in the bonus.
	data := loadFixture(t, "playbyplay_nba_multi_plays.json")
	var got GameStatus
	poller, err := NewPoller(&State{GameID: "999", Sport: "nba"}, &recordSink{}, func(context.Context) (espn.Data, error) { return data, nil })
	if err != nil {
		t.Fatal(err)
	}
	poller.StatusSink = StatusFunc(func(s GameStatus) { got = s })
	if _, err := poller.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got.AwayCounts == nil || got.HomeCounts == nil {
		t.Fatalf("no counts: %+v", got)
	}
	if *got.AwayCounts != (TeamCounts{Timeouts: 3, TimeoutSlots: 7, Fouls: 5, Bonus: "double"}) ||
		*got.HomeCounts != (TeamCounts{Timeouts: 3, TimeoutSlots: 7, Fouls: 5, Bonus: "double"}) {
		t.Errorf("away %+v home %+v", *got.AwayCounts, *got.HomeCounts)
	}

	// Not in play: nothing shown. The WNBA fixture is a final game.
	final := loadFixture(t, "playbyplay_wnba_multi_plays.json")
	poller, _ = NewPoller(&State{GameID: "998", Sport: "wnba"}, &recordSink{}, func(context.Context) (espn.Data, error) { return final, nil })
	poller.StatusSink = StatusFunc(func(s GameStatus) { got = s })
	if _, err := poller.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got.AwayCounts != nil || got.HomeCounts != nil {
		t.Errorf("final game has counts: %+v %+v", got.AwayCounts, got.HomeCounts)
	}
}

func TestTeamCountsBonusStates(t *testing.T) {
	c := func(state string) espn.Data {
		return espn.Data{"timeoutsRemaining": json.Number("2"), "fouls": map[string]any{"teamFoulsCurrent": json.Number("4"), "bonusState": state}}
	}
	for state, want := range map[string]string{"NONE": "", "": "", "DOUBLE": "double", "SINGLE": "single", "ONE_AND_ONE": "single"} {
		if got := teamCounts(c(state), nil); got.Bonus != want || got.Timeouts != 2 || got.Fouls != 4 {
			t.Errorf("%q: %+v", state, got)
		}
	}
	if teamCounts(espn.Data{}, nil) != nil || teamCounts(nil, nil) != nil {
		t.Error("no data should be nil")
	}
}

func TestPeriodTimeoutCap(t *testing.T) {
	comp := func(used string) espn.Data { return espn.Data{"timeoutsUsed": json.Number(used)} }
	for _, c := range []struct {
		name        string
		left, slots int
		used        string
		limit       int
		overtime    bool
		wantLeft    int
		wantSlots   int
	}{
		{"4th: six left, four allowed", 6, 7, "0", 4, false, 4, 7},
		{"4th: one used already", 6, 7, "1", 4, false, 3, 7},
		{"4th: fewer left than the cap", 3, 7, "0", 4, false, 3, 7},
		{"4th: used the quarter's four", 3, 7, "4", 4, false, 0, 7},
		{"OT: two allowed", 3, 9, "0", 2, true, 2, 2},
		{"OT: one used", 3, 9, "1", 2, true, 1, 2},
		{"OT: both used, ESPN still shows one", 1, 9, "2", 2, true, 0, 2},
	} {
		tc := &TeamCounts{Timeouts: c.left, TimeoutSlots: c.slots}
		capTimeouts(tc, comp(c.used), c.limit, c.overtime)
		if tc.Timeouts != c.wantLeft || tc.TimeoutSlots != c.wantSlots {
			t.Errorf("%s: got %+v, want %d of %d", c.name, *tc, c.wantLeft, c.wantSlots)
		}
	}
	capTimeouts(nil, nil, 4, false) // no counts: nothing to cap
}

func TestCollegeTimeouts(t *testing.T) {
	// A team's TimeoutSlots - Timeouts is what it has taken; ESPN's own
	// remaining count is replaced.
	for _, c := range []struct {
		name         string
		period       int
		left, slots  int
		wantL, wantS int
	}{
		{"1st half, none taken", 1, 4, 4, 4, 4},
		{"2nd half, two taken", 2, 2, 4, 2, 4},
		{"overtime adds one", 3, 4, 4, 5, 5},
		{"5OT, none taken", 7, 4, 4, 9, 9},
		{"5OT, three taken", 7, 1, 4, 6, 9},
		{"more taken than given", 2, 0, 6, 0, 4},
	} {
		tc := &TeamCounts{Timeouts: c.left, TimeoutSlots: c.slots}
		capCollegeTimeouts(tc, c.period)
		if tc.Timeouts != c.wantL || tc.TimeoutSlots != c.wantS {
			t.Errorf("%s: got %+v, want %d of %d", c.name, *tc, c.wantL, c.wantS)
		}
	}
	capCollegeTimeouts(nil, 3)
}

func TestStatusRecords(t *testing.T) {
	data := loadFixture(t, "playbyplay_multi_plays.json")
	comp := espn.Competition(data)
	home, away := espn.Teams(comp)
	away["record"] = []any{
		map[string]any{"type": "total", "summary": "3-1"},
		map[string]any{"type": "vsconf", "summary": "1-0"},
	}
	home["record"] = []any{map[string]any{"type": "total", "summary": "2-2"}}
	comp["series"] = []any{map[string]any{"type": "playoff", "competitors": []any{
		map[string]any{"id": away["id"], "wins": json.Number("2")},
		map[string]any{"id": home["id"], "wins": json.Number("1")},
	}}}
	var got GameStatus
	poller, err := NewPoller(&State{GameID: "999", Sport: "nfl"}, &recordSink{}, func(context.Context) (espn.Data, error) { return data, nil })
	if err != nil {
		t.Fatal(err)
	}
	poller.StatusSink = StatusFunc(func(s GameStatus) { got = s })
	if _, err := poller.Poll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if want := (TeamRecord{Overall: "3-1", Conf: "1-0", SeriesWins: "2"}); got.AwayRecord != want {
		t.Errorf("away %+v, want %+v", got.AwayRecord, want)
	}
	if want := (TeamRecord{Overall: "2-2", SeriesWins: "1"}); got.HomeRecord != want {
		t.Errorf("home %+v, want %+v", got.HomeRecord, want)
	}
}

func TestStatusPreseason(t *testing.T) {
	data := loadFixture(t, "playbyplay_multi_plays.json")
	status := func() GameStatus {
		var got GameStatus
		poller, err := NewPoller(&State{GameID: "999", Sport: "nfl"}, &recordSink{}, func(context.Context) (espn.Data, error) { return data, nil })
		if err != nil {
			t.Fatal(err)
		}
		poller.StatusSink = StatusFunc(func(s GameStatus) { got = s })
		if _, err := poller.Poll(context.Background()); err != nil {
			t.Fatal(err)
		}
		return got
	}
	if status().Preseason {
		t.Error("the fixture is not a preseason game")
	}
	espn.Map(data["header"])["season"] = map[string]any{"type": json.Number("1")}
	if !status().Preseason {
		t.Error("season type 1 is the preseason")
	}
}

func TestFootballPeriodBreak(t *testing.T) {
	endPeriod := espn.Data{"type": espn.Data{"text": "End Period"}, "period": espn.Data{"number": json.Number("3")}}
	snap := espn.Data{"type": espn.Data{"text": "Rush"}, "period": espn.Data{"number": json.Number("3")}}
	feed := func(statusPeriod string, finished bool, plays ...espn.Data) *Feed {
		return &Feed{
			Data:     espn.Data{"status": espn.Data{"period": json.Number(statusPeriod)}},
			Plays:    plays,
			Finished: finished,
		}
	}
	cases := []struct {
		name  string
		sport string
		f     *Feed
		want  bool
	}{
		{"end of the 3rd, ESPN still on 3", "cfb", feed("3", false, snap, endPeriod), true},
		{"nfl too", "nfl", feed("3", false, snap, endPeriod), true},
		{"ESPN already on the 4th", "cfb", feed("4", false, snap, endPeriod), false},
		{"a snap after it", "cfb", feed("3", false, endPeriod, snap), false},
		{"final", "cfb", feed("3", true, snap, endPeriod), false},
		{"basketball has its own status", "nba", feed("3", false, snap, endPeriod), false},
		{"no plays", "cfb", feed("3", false), false},
	}
	for _, c := range cases {
		if got := footballPeriodBreak(c.sport, c.f); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

func TestMLBSituation(t *testing.T) {
	data := loadFixture(t, "playbyplay_mlb_multi_plays.json")
	typ := espn.Map(espn.Status(data)["type"])
	typ["state"] = "in"
	typ["name"] = "STATUS_IN_PROGRESS"
	plays := espn.ExtractPlays(data)
	got := situation("mlb", &Feed{Data: data, Plays: plays})
	if !regexp.MustCompile(`^(\d-\d, )?\d outs?(, \d on)?$`).MatchString(got) {
		t.Errorf("situation %q", got)
	}
	if got := situation("mlb", &Feed{Data: data, Plays: plays, Finished: true}); got != "" {
		t.Errorf("finished: %q", got)
	}
	if got := situation("mlb", &Feed{Data: data}); got != "" {
		t.Errorf("no plays: %q", got)
	}
}

func TestMLBMatchup(t *testing.T) {
	play := func(id, kind, half, text string) espn.Data {
		return espn.Data{"id": id, "text": text,
			"type":   map[string]any{"type": kind},
			"period": map[string]any{"type": half}}
	}
	data := loadFixture(t, "playbyplay_mlb_multi_plays.json")
	typ := espn.Map(espn.Status(data)["type"])
	typ["state"] = "in"
	typ["name"] = "STATUS_IN_PROGRESS"
	feed := func(plays ...espn.Data) *Feed { return &Feed{Data: data, Plays: plays} }
	top := play("101", "start-batterpitcher", "Top", "Gavin Williams pitches to Sam Antonacci")
	pitch := play("102", "pitch", "Top", "Pitch 1 : Ball 1")
	p, b, side := mlbMatchup("mlb", feed(top, pitch))
	if p != "Gavin Williams" || b != "Sam Antonacci" || side != "away" {
		t.Errorf("top: %q %q %q", p, b, side)
	}
	bot := play("201", "start-batterpitcher", "Bottom", "Sean Burke pitches to Patrick Bailey")
	if _, _, side := mlbMatchup("mlb", feed(top, bot)); side != "home" {
		t.Errorf("bottom: %q", side)
	}
	end := play("299", "end-inning", "End", "End of the 3rd inning")
	if p, b, side := mlbMatchup("mlb", feed(top, bot, end)); p != "" || b != "" || side != "" {
		t.Errorf("after the inning: %q %q %q", p, b, side)
	}
	result := play("1990001", "play-result", "Top", "Antonacci walked.")
	if p, b, side := mlbMatchup("mlb", feed(top, pitch, result)); p != "Gavin Williams" || b != "" || side != "away" {
		t.Errorf("after the result: %q %q %q (the batter goes, the pitcher stays)", p, b, side)
	}
	steal := play("103", "play-result", "Top", "Antonacci stole second.")
	if _, b, _ := mlbMatchup("mlb", feed(top, pitch, steal)); b != "Sam Antonacci" {
		t.Errorf("after a steal mid at-bat: batter %q", b)
	}
	next := play("2000000", "start-batterpitcher", "Top", "Gavin Williams pitches to Brenton Doyle")
	if _, b, _ := mlbMatchup("mlb", feed(top, pitch, result, next)); b != "Brenton Doyle" {
		t.Errorf("the next batter: %q", b)
	}
	if p, _, _ := mlbMatchup("nfl", feed(top)); p != "" {
		t.Error("another sport")
	}
}

func TestMLBPitchCarriesTheBatter(t *testing.T) {
	play := func(id, kind, text string) espn.Data {
		return espn.Data{"id": id, "text": text,
			"type":   map[string]any{"type": kind, "text": text},
			"period": map[string]any{"type": "Top", "number": 3}}
	}
	plays := []espn.Data{
		play("101", "start-batterpitcher", "Gavin Williams pitches to Sam Antonacci"),
		play("102", "pitch", "Pitch 1 : Ball 1"),
		play("103", "pitch", "Pitch 2 : Strike 1 Looking"),
		play("201", "start-batterpitcher", "Gavin Williams pitches to Brenton Doyle"),
		play("202", "pitch", "Pitch 1 : Strike 1 Swinging"),
	}
	ctxs := mlbContexts(plays)
	for id, want := range map[string]string{"102": "Sam Antonacci", "103": "Sam Antonacci", "202": "Brenton Doyle", "101": ""} {
		if got := ctxs[id].batter; got != want {
			t.Errorf("play %s: batter %q, want %q", id, got, want)
		}
	}
	args := ToastSink{}.Args(Event{Body: "Ball 1", Batter: "Sam Antonacci", Title: "CHW 0 · Top 3 · CLE 0"})
	if args[5] != "Ball 1 · Sam Antonacci" {
		t.Errorf("toast body %q", args[5])
	}
	if args := (ToastSink{}).Args(Event{Body: "Single to left"}); args[5] != "Single to left" {
		t.Errorf("no batter: %q", args[5])
	}
}

func TestNHLIcingTeam(t *testing.T) {
	shot := func(period int, team string, x float64) espn.Data {
		return espn.Data{"text": "shot", "type": map[string]any{"text": "Shot"},
			"period":     map[string]any{"number": json.Number(strconv.Itoa(period))},
			"team":       map[string]any{"id": team},
			"coordinate": map[string]any{"x": json.Number(strconv.FormatFloat(x, 'f', -1, 64))}}
	}
	icing := func(period int, x float64) espn.Data {
		p := shot(period, "", x)
		p["text"], p["type"] = "Icing", map[string]any{"text": "Stoppage"}
		delete(p, "team")
		return p
	}
	data := espn.Data{"header": map[string]any{"competitions": []any{map[string]any{"competitors": []any{
		map[string]any{"homeAway": "home", "id": "1", "team": map[string]any{"id": "1", "abbreviation": "BOS"}},
		map[string]any{"homeAway": "away", "id": "15", "team": map[string]any{"id": "15", "abbreviation": "PHI"}},
	}}}}}
	// Period 1: BOS shoots at +x (so it defends -x), PHI at -x.
	plays := []espn.Data{shot(1, "1", 70), shot(1, "1", 60), shot(1, "15", -60), shot(1, "15", -75),
		shot(2, "1", -65), shot(2, "1", -70)}
	f := &Feed{Data: data, Plays: plays, Home: TeamScore{Abbr: "BOS"}, Away: TeamScore{Abbr: "PHI"}}
	for _, c := range []struct {
		name string
		p    espn.Data
		want string
	}{
		{"puck shot from BOS's end", icing(1, -58), "BOS"},
		{"puck shot from PHI's end", icing(1, 40), "PHI"},
		{"second period: ends switch", icing(2, -30), "PHI"},
		{"third period uses the second's shots", icing(3, -30), "BOS"},
		{"no coordinate", espn.Data{"text": "Icing", "period": map[string]any{"number": json.Number("1")}}, ""},
		{"not an icing", shot(1, "1", -58), ""},
		{"overtime has no known ends", icing(4, -58), ""},
	} {
		if got := nhlIcingTeam(f, c.p); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if icingDisplay("BOS") != "Icing (BOS)" || icingDisplay("") != "" {
		t.Errorf("icingDisplay %q", icingDisplay("BOS"))
	}
	if (Event{Body: "Icing", Display: "Icing (BOS)"}).BodyText() != "Icing (BOS)" || (Event{Body: "Icing"}).BodyText() != "Icing" {
		t.Error("BodyText")
	}
}

func TestAnnotateNames(t *testing.T) {
	data := espn.Data{"boxscore": map[string]any{"players": []any{
		map[string]any{"team": map[string]any{"abbreviation": "PHI"}, "statistics": []any{map[string]any{"athletes": []any{
			map[string]any{"athlete": map[string]any{"displayName": "Nikita Zadorov"}},
			map[string]any{"athlete": map[string]any{"displayName": "Sean Walker"}},
			map[string]any{"athlete": map[string]any{"displayName": "Sam Smith"}},
		}}}},
		map[string]any{"team": map[string]any{"abbreviation": "BOS"}, "statistics": []any{map[string]any{"athletes": []any{
			map[string]any{"athlete": map[string]any{"displayName": "Noel Acciari"}},
			map[string]any{"athlete": map[string]any{"displayName": "Sam Smith"}}, // same name, other team
		}}}},
	}}}
	roster := rosterTeams(data)
	for in, want := range map[string]string{
		"Nikita Zadorov hit Noel Acciari":     "Nikita Zadorov (PHI) hit Noel Acciari (BOS)",
		"Giveaway by Sean Walker":             "Giveaway by Sean Walker (PHI)",
		"Sam Smith hit Noel Acciari":          "Sam Smith hit Noel Acciari (BOS)", // shared name left alone
		"Icing":                               "Icing",
		"Nikita Zadorovsky":                   "Nikita Zadorovsky", // inside a longer word
		"Nikita Zadorov (PHI) already marked": "Nikita Zadorov (PHI) already marked",
	} {
		if got := annotateNames(in, roster); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestFootballCounts(t *testing.T) {
	feed := func(state string, period int, away, home any) *Feed {
		comp := func(side string, used any) espn.Data {
			c := espn.Data{"homeAway": side}
			if used != nil {
				c["timeoutsUsed"] = used
			}
			return c
		}
		return &Feed{Data: espn.Data{
			"header": espn.Data{"competitions": []any{espn.Data{
				"competitors": []any{comp("away", away), comp("home", home)},
				"status":      espn.Data{"period": json.Number(strconv.Itoa(period)), "type": espn.Data{"state": state}},
			}}},
		}}
	}
	for _, c := range []struct {
		name       string
		f          *Feed
		away, home *TeamCounts
	}{
		{"start of the half", feed("in", 3, json.Number("0"), json.Number("0")),
			&TeamCounts{Timeouts: 3, TimeoutSlots: 3}, &TeamCounts{Timeouts: 3, TimeoutSlots: 3}},
		{"two used, one used", feed("in", 4, "2", json.Number("1")),
			&TeamCounts{Timeouts: 1, TimeoutSlots: 3}, &TeamCounts{Timeouts: 2, TimeoutSlots: 3}},
		{"more than allowed stays at none", feed("in", 2, json.Number("4"), json.Number("3")),
			&TeamCounts{Timeouts: 0, TimeoutSlots: 3}, &TeamCounts{Timeouts: 0, TimeoutSlots: 3}},
		{"overtime has two", feed("in", 5, json.Number("1"), json.Number("0")),
			&TeamCounts{Timeouts: 1, TimeoutSlots: 2}, &TeamCounts{Timeouts: 2, TimeoutSlots: 2}},
		{"no counter", feed("in", 1, nil, nil), nil, nil},
		{"not in play", feed("pre", 0, json.Number("0"), json.Number("0")), nil, nil},
	} {
		away, home := footballCounts(c.f)
		if !reflect.DeepEqual(away, c.away) || !reflect.DeepEqual(home, c.home) {
			t.Errorf("%s: got %+v %+v, want %+v %+v", c.name, away, home, c.away, c.home)
		}
	}
	final := feed("in", 4, json.Number("1"), json.Number("1"))
	final.Finished = true
	if away, home := footballCounts(final); away != nil || home != nil {
		t.Errorf("final game has counts: %+v %+v", away, home)
	}
}

func TestCollegeCounts(t *testing.T) {
	feed := func(name string, period int, away, home any) *Feed {
		comp := func(side string, used any) espn.Data {
			c := espn.Data{"homeAway": side}
			if used != nil {
				c["timeoutsUsed"] = used
			}
			return c
		}
		return &Feed{Data: espn.Data{
			"header": espn.Data{"competitions": []any{espn.Data{
				"competitors": []any{comp("away", away), comp("home", home)},
				"status": espn.Data{"period": json.Number(strconv.Itoa(period)),
					"type": espn.Data{"state": "in", "name": name}},
			}}},
		}}
	}
	n := func(v int) json.Number { return json.Number(strconv.Itoa(v)) }
	counts := func(away, home int) []*TeamCounts {
		return []*TeamCounts{{Timeouts: away, TimeoutSlots: 3}, {Timeouts: home, TimeoutSlots: 3}}
	}
	otCounts := func(away, home int) []*TeamCounts {
		return []*TeamCounts{{Timeouts: away, TimeoutSlots: 1}, {Timeouts: home, TimeoutSlots: 1}}
	}
	type step struct {
		name string
		f    *Feed
		want []*TeamCounts // nil: no counts
	}
	check := func(p *Poller, steps []step) {
		t.Helper()
		for _, c := range steps {
			away, home := p.collegeCounts(c.f)
			var got []*TeamCounts
			if away != nil || home != nil {
				got = []*TeamCounts{away, home}
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
			}
		}
	}
	live := "STATUS_IN_PROGRESS"
	// Watched from the start: DEL @ MTSU on 2026-10-13 (counter 1-1 at the
	// break, DEL took two more) and FIU @ JXST (FIU used all three in the half).
	check(&Poller{}, []step{
		{"first quarter, none used", feed(live, 1, n(0), n(0)), counts(3, 3)},
		{"first half, one used", feed(live, 2, n(1), n(0)), counts(2, 3)},
		{"end of the half", feed(live, 2, n(3), n(1)), counts(0, 2)},
		{"halftime shows the second half's three", feed("STATUS_HALFTIME", 2, n(3), n(1)), counts(3, 3)},
		{"third quarter, none taken yet", feed(live, 3, n(3), n(1)), counts(3, 3)},
		{"one taken by the home side", feed(live, 3, n(3), n(2)), counts(3, 2)},
		{"fourth quarter", feed(live, 4, n(6), n(3)), counts(0, 1)},
		{"charged beyond three is none left", feed(live, 4, n(7), n(3)), counts(0, 1)},
		{"overtime: one each", feed(live, 5, n(6), n(3)), otCounts(1, 1)},
		{"overtime: the home side takes it", feed(live, 5, n(6), n(4)), otCounts(1, 0)},
		{"second overtime: a new one each", feed(live, 6, n(6), n(4)), otCounts(1, 1)},
		{"second overtime: both taken", feed(live, 6, n(7), n(5)), otCounts(0, 0)},
		{"no counter", feed(live, 3, nil, nil), nil},
	})
	// Joined at the break: the counter then is the first half's total.
	check(&Poller{}, []step{
		{"joined at halftime", feed("STATUS_HALFTIME", 2, n(2), n(1)), counts(3, 3)},
		{"second half after it", feed(live, 3, n(3), n(1)), counts(2, 3)},
	})
	// Joined inside an overtime: that period shows nothing, the next one does.
	check(&Poller{}, []step{
		{"joined in the first overtime", feed(live, 5, n(6), n(3)), nil},
		{"still nothing as it goes on", feed(live, 5, n(7), n(3)), nil},
		{"second overtime starts", feed(live, 6, n(7), n(3)), otCounts(1, 1)},
	})
	// Joined in the second half: nothing, unless no timeout has been used.
	check(&Poller{}, []step{
		{"joined in the 3rd with timeouts used", feed(live, 3, n(1), n(0)), nil},
		{"still nothing as it goes on", feed(live, 4, n(2), n(0)), nil},
	})
	check(&Poller{}, []step{
		{"joined in the 3rd, none used", feed(live, 3, n(0), n(0)), counts(3, 3)},
		{"first one taken", feed(live, 3, n(1), n(0)), counts(2, 3)},
		{"later", feed(live, 4, n(2), n(1)), counts(1, 2)},
	})
	// One team used none and the other did: still unknown.
	check(&Poller{}, []step{
		{"one side with no timeouts, the other not", feed(live, 3, n(0), n(1)), nil},
	})
	final := feed(live, 4, n(1), n(1))
	final.Finished = true
	check(&Poller{}, []step{
		{"final game", final, nil},
		{"not in play", &Feed{Data: espn.Data{"header": espn.Data{"competitions": []any{espn.Data{
			"status": espn.Data{"period": json.Number("0"), "type": espn.Data{"state": "pre"}},
		}}}}}, nil},
	})
}

func TestHalftimeEnds(t *testing.T) {
	feed := func(status string, plays ...espn.Data) *Feed {
		f := &Feed{Data: espn.Data{"header": espn.Data{"competitions": []any{espn.Data{
			"status": espn.Data{"type": espn.Data{"name": status}},
		}}}}}
		f.Plays = plays
		return f
	}
	half := func(typ, wallclock string) espn.Data {
		return espn.Data{"type": espn.Data{"text": typ}, "wallclock": wallclock}
	}
	quarter := func(n int, wallclock string) espn.Data {
		return espn.Data{"type": espn.Data{"text": "End Period"}, "period": espn.Data{"number": json.Number(strconv.Itoa(n))}, "wallclock": wallclock}
	}
	start := time.Date(2026, 10, 12, 1, 47, 26, 0, time.UTC)
	want := start.Add(nflHalftime)
	if got := halftimeEnds("cfb", feed("STATUS_HALFTIME", quarter(1, "2026-10-12T01:00:00Z"), quarter(2, "2026-10-12T01:47:26Z"))); !got.Equal(start.Add(cfbHalftime)) {
		t.Errorf("college halftime: got %v", got)
	}
	if got := halftimeEnds("cfb", feed("STATUS_HALFTIME", half("End of Half", "2026-10-12T01:47:26Z"))); !got.Equal(start.Add(cfbHalftime)) {
		t.Errorf("college halftime from End of Half: got %v", got)
	}
	if got := halftimeEnds("nfl", feed("STATUS_HALFTIME", half("Pass", "2026-10-12T01:40:00Z"), half("End of Half", "2026-10-12T01:47:26Z"))); !got.Equal(want) {
		t.Errorf("halftime: got %v, want %v", got, want)
	}
	// The NBA's 2nd quarter, found even when later plays follow it; men's
	// college basketball's break comes after the 1st (and last) period of the
	// first half.
	nbaEnd := time.Date(2026, 11, 3, 1, 7, 15, 0, time.UTC)
	if got := halftimeEnds("nba", feed("STATUS_HALFTIME", quarter(1, "2026-11-03T00:36:41Z"), quarter(2, "2026-11-03T01:07:15Z"), half("Substitution", "2026-11-03T01:07:30Z"))); !got.Equal(nbaEnd.Add(nbaHalftime)) {
		t.Errorf("NBA halftime: got %v", got)
	}
	cbbEnd := time.Date(2026, 11, 1, 15, 33, 57, 0, time.UTC)
	if got := halftimeEnds("cbb", feed("STATUS_HALFTIME", quarter(1, "2026-11-01T15:33:57Z"))); !got.Equal(cbbEnd.Add(cbbHalftime)) {
		t.Errorf("college basketball halftime: got %v", got)
	}
	for name, got := range map[string]time.Time{
		"NBA first quarter":     halftimeEnds("nba", feed("STATUS_HALFTIME", quarter(1, "2026-11-03T00:36:41Z"))),
		"NBA third quarter":     halftimeEnds("nba", feed("STATUS_HALFTIME", quarter(3, "2026-11-03T01:49:53Z"))),
		"cbb second half":       halftimeEnds("cbb", feed("STATUS_HALFTIME", quarter(2, "2026-11-01T16:58:07Z"))),
		"NBA not at halftime":   halftimeEnds("nba", feed("STATUS_IN_PROGRESS", quarter(2, "2026-11-03T01:07:15Z"))),
		"not halftime":          halftimeEnds("nfl", feed("STATUS_IN_PROGRESS", half("End of Half", "2026-10-12T01:47:26Z"))),
		"college first quarter": halftimeEnds("cfb", feed("STATUS_HALFTIME", quarter(1, "2026-10-12T01:47:26Z"))),
		"baseball":              halftimeEnds("mlb", feed("STATUS_HALFTIME", half("End of Half", "2026-10-12T01:47:26Z"))),
		"no end play":           halftimeEnds("nfl", feed("STATUS_HALFTIME", half("Pass", "2026-10-12T01:40:00Z"))),
		"no stamp":              halftimeEnds("nfl", feed("STATUS_HALFTIME", half("End of Half", ""))),
	} {
		if !got.IsZero() {
			t.Errorf("%s: got %v, want none", name, got)
		}
	}
}

func TestStartedBeforeStatus(t *testing.T) {
	build := func(state string, period int) (espn.Data, []espn.Data) {
		comp := func(side string) espn.Data { return espn.Data{"homeAway": side} }
		data := espn.Data{"header": espn.Data{"competitions": []any{espn.Data{
			"competitors": []any{comp("away"), comp("home")},
			"status": espn.Data{"displayClock": "0:00", "period": json.Number("0"),
				"type": espn.Data{"state": state, "name": "STATUS_SCHEDULED"}},
		}}}}
		play := espn.Data{"id": "1", "type": espn.Data{"text": "Kickoff"},
			"period": espn.Data{"number": json.Number(strconv.Itoa(period)), "displayValue": "1st Quarter"},
			"clock":  espn.Data{"displayValue": "15:00"}}
		return data, []espn.Data{play}
	}
	p := &Poller{Sport: "cfb"}

	data, plays := build("pre", 1)
	startedBeforeStatus("cfb", data, plays)
	f := p.newFeed(data, plays, false)
	if !inPlay(f) || f.Clock != "15:00" || f.Period != "1st Quarter" {
		t.Errorf("not live: inPlay=%v clock=%q period=%q", inPlay(f), f.Clock, f.Period)
	}
	if f.Away.Score != "0" || f.Home.Score != "0" {
		t.Errorf("scores %q-%q, want 0-0 when the play has none", f.Away.Score, f.Home.Score)
	}
	away, home := p.collegeCounts(f)
	if away == nil || home == nil || away.Timeouts != 3 || home.Timeouts != 3 {
		t.Errorf("counts at the kickoff: %+v %+v, want 3 each", away, home)
	}

	for name, c := range map[string]struct {
		sport, state string
		period       int
		plays        bool
	}{
		"no plays":       {"cfb", "pre", 1, false},
		"already in":     {"cfb", "in", 1, true},
		"a later period": {"cfb", "pre", 2, true},
		"another sport":  {"nba", "pre", 1, true},
		"final":          {"cfb", "post", 1, true},
	} {
		data, plays := build(c.state, c.period)
		if !c.plays {
			plays = nil
		}
		startedBeforeStatus(c.sport, data, plays)
		got := espn.Str(espn.Map(espn.Status(data)["type"])["state"])
		if got != c.state {
			t.Errorf("%s: state changed to %q", name, got)
		}
	}
}

func TestStartedBeforeStatusScoreFromPlay(t *testing.T) {
	data := espn.Data{"header": espn.Data{"competitions": []any{espn.Data{
		"competitors": []any{espn.Data{"homeAway": "away", "score": "0"}, espn.Data{"homeAway": "home", "score": "0"}},
		"status":      espn.Data{"type": espn.Data{"state": "pre"}},
	}}}}
	plays := []espn.Data{{"id": "1", "awayScore": json.Number("0"), "homeScore": json.Number("6"),
		"period": espn.Data{"number": json.Number("1")}}}
	startedBeforeStatus("cfb", data, plays)
	f := (&Poller{Sport: "cfb"}).newFeed(data, plays, false)
	if f.Away.Score != "0" || f.Home.Score != "6" {
		t.Errorf("scores %s-%s, want 0-6 from the play", f.Away.Score, f.Home.Score)
	}
}

func TestCollegeTimeoutVerdicts(t *testing.T) {
	clock := time.Date(2026, 10, 14, 20, 0, 0, 0, time.UTC)
	p := &Poller{Sport: "cfb", Now: func() time.Time { return clock }}
	play := func(id, text, typ string) espn.Data {
		return espn.Data{"id": id, "text": text, "type": espn.Data{"text": typ},
			"period": espn.Data{"number": json.Number("1")}}
	}
	feed := func(away, home int, plays ...espn.Data) *Feed {
		c := func(side string, n int) espn.Data {
			return espn.Data{"homeAway": side, "timeoutsUsed": json.Number(strconv.Itoa(n))}
		}
		return &Feed{Plays: plays, Data: espn.Data{"header": espn.Data{"competitions": []any{espn.Data{
			"competitors": []any{c("away", away), c("home", home)}}}}}}
	}
	snap := play("1", "(14:50) rush for 3 yards", "Rush")
	t1 := play("2", "Timeout Kennesaw State, clock 05:57", "Timeout")
	t2 := play("3", "Timeout Kennesaw State, clock 14:07", "Timeout")
	t3 := play("4", "Timeout Missouri State, clock 10:00", "Timeout")

	// First poll: a row already there has no verdict.
	f := feed(0, 0, snap, t1)
	p.collegeTimeoutVerdicts(f)
	if _, ok := f.Charged["2"]; ok {
		t.Error("row seen on the first poll got a verdict")
	}
	// A row with no rise of the counter is an official's.
	clock = clock.Add(10 * time.Second)
	f = feed(0, 0, snap, t1, t2)
	p.collegeTimeoutVerdicts(f)
	if c, ok := f.Charged["3"]; !ok || c {
		t.Errorf("no rise: verdict %v %v, want uncharged", c, ok)
	}
	// The counter rises, then the row arrives: charged.
	clock = clock.Add(10 * time.Second)
	p.collegeTimeoutVerdicts(feed(1, 0, snap, t1, t2))
	clock = clock.Add(10 * time.Second)
	f = feed(1, 0, snap, t1, t2, t3)
	p.collegeTimeoutVerdicts(f)
	if c, ok := f.Charged["4"]; !ok || !c {
		t.Errorf("after a rise: verdict %v %v, want charged", c, ok)
	}
	if got := f.Charged["3"]; got {
		t.Error("an earlier verdict changed")
	}
	// The label follows the verdict, whatever the rules say.
	body := footballPlays{f}.Message(t3).Body
	if !strings.Contains(body, "Timeout Missouri State") {
		t.Errorf("charged row: %q", body)
	}
	body = footballPlays{f}.Message(t2).Body
	if !strings.Contains(body, "Official timeout") {
		t.Errorf("uncharged row: %q", body)
	}
	// A rise nobody claims runs out.
	p.collegeTimeoutVerdicts(feed(2, 0, snap, t1, t2, t3))
	clock = clock.Add(2 * time.Minute)
	t4 := play("5", "Timeout Kennesaw State, clock 09:00", "Timeout")
	f = feed(2, 0, snap, t1, t2, t3, t4)
	p.collegeTimeoutVerdicts(f)
	if c, ok := f.Charged["5"]; !ok || c {
		t.Errorf("stale credit: verdict %v %v, want uncharged", c, ok)
	}
}

func TestStatusBehindAtPeriodBreaks(t *testing.T) {
	build := func(name string, statusPeriod, playPeriod int, playType string) (espn.Data, []espn.Data) {
		data := espn.Data{"header": espn.Data{"competitions": []any{espn.Data{
			"competitors": []any{espn.Data{"homeAway": "away", "timeoutsUsed": json.Number("3")}, espn.Data{"homeAway": "home", "timeoutsUsed": json.Number("1")}},
			"status": espn.Data{"displayClock": "0:00", "period": json.Number(strconv.Itoa(statusPeriod)),
				"type": espn.Data{"state": "in", "name": name}},
		}}}}
		play := espn.Data{"id": "1", "type": espn.Data{"text": playType},
			"period": espn.Data{"number": json.Number(strconv.Itoa(playPeriod)), "displayValue": "3rd Quarter"},
			"clock":  espn.Data{"displayValue": "15:00"}}
		return data, []espn.Data{play}
	}
	for name, c := range map[string]struct {
		status     string
		sp, pp     int
		typ        string
		wantLive   bool
		wantPeriod string
	}{
		"kickoff of the 3rd at halftime": {"STATUS_HALFTIME", 2, 3, "Kickoff", true, "3rd Quarter"},
		"kickoff of the 2nd at a break":  {"STATUS_END_PERIOD", 1, 2, "Kickoff", true, "3rd Quarter"},
		"the End Period row itself":      {"STATUS_HALFTIME", 2, 2, "End Period", false, ""},
		"halftime with the 2nd's plays":  {"STATUS_HALFTIME", 2, 2, "Pass Reception", false, ""},
		"already in progress":            {"STATUS_IN_PROGRESS", 3, 3, "Kickoff", false, ""},
	} {
		data, plays := build(c.status, c.sp, c.pp, c.typ)
		startedBeforeStatus("cfb", data, plays)
		f := (&Poller{Sport: "cfb"}).newFeed(data, plays, false)
		live := espn.Str(espn.Map(espn.Status(data)["type"])["name"]) == "STATUS_IN_PROGRESS" && c.status != "STATUS_IN_PROGRESS"
		if live != c.wantLive {
			t.Errorf("%s: live=%v, want %v", name, live, c.wantLive)
		}
		if c.wantLive && (f.Period != c.wantPeriod || f.Clock != "15:00" || footballPeriodBreak("cfb", f)) {
			t.Errorf("%s: period %q clock %q", name, f.Period, f.Clock)
		}
	}
}

func TestHalftimeFromEndOfHalfRow(t *testing.T) {
	for name, c := range map[string]struct {
		sport, typ, status string
		period, statusPer  int
		want               bool
	}{
		"cfb End Period of the 2nd, status behind":   {"cfb", "End Period", "STATUS_IN_PROGRESS", 2, 2, true},
		"cfb End of Half, status behind":             {"cfb", "End of Half", "STATUS_IN_PROGRESS", 2, 2, true},
		"nfl End of Half, status behind":             {"nfl", "End of Half", "STATUS_IN_PROGRESS", 2, 2, true},
		"cfb End Period of the 1st":                  {"cfb", "End Period", "STATUS_IN_PROGRESS", 1, 1, false},
		"cfb status already in the 3rd":              {"cfb", "End Period", "STATUS_IN_PROGRESS", 2, 3, false},
		"cfb End of Half, status already in the 3rd": {"cfb", "End of Half", "STATUS_IN_PROGRESS", 2, 3, false},
		"cfb ordinary play":                          {"cfb", "Rush", "STATUS_IN_PROGRESS", 2, 2, false},
	} {
		data := espn.Data{"header": espn.Data{"competitions": []any{espn.Data{
			"status": espn.Data{"displayClock": "0:00", "period": json.Number(strconv.Itoa(c.statusPer)),
				"type": espn.Data{"state": "in", "name": c.status}},
		}}}}
		play := espn.Data{"id": "1", "type": espn.Data{"text": c.typ}, "wallclock": "2026-10-16T01:12:34Z",
			"period": espn.Data{"number": json.Number(strconv.Itoa(c.period))}, "clock": espn.Data{"displayValue": "0:00"}}
		plays := []espn.Data{play}
		startedBeforeStatus(c.sport, data, plays)
		f := (&Poller{Sport: c.sport}).newFeed(data, plays, false)
		got := !halftimeEnds(c.sport, f).IsZero()
		if got != c.want {
			t.Errorf("%s: halftime countdown %v, want %v", name, got, c.want)
		}
	}
}

func TestCollegeFirstHalfSurvivesRestart(t *testing.T) {
	feed := func(name string, period int, away, home int) *Feed {
		comp := func(side string, used int) espn.Data {
			return espn.Data{"homeAway": side, "timeoutsUsed": json.Number(strconv.Itoa(used))}
		}
		return &Feed{Data: espn.Data{
			"header": espn.Data{"competitions": []any{espn.Data{
				"competitors": []any{comp("away", away), comp("home", home)},
				"status": espn.Data{"period": json.Number(strconv.Itoa(period)),
					"type": espn.Data{"state": "in", "name": name}},
			}}},
		}}
	}
	live := "STATUS_IN_PROGRESS"
	dir := t.TempDir()
	store := func() *HalfStore { return NewHalfStore(Paths{CacheDir: dir}) }
	poller := func(game string) *Poller {
		return &Poller{State: &State{GameID: game}, FirstHalfStore: store()}
	}
	left := func(p *Poller, f *Feed) [2]int {
		a, h := p.collegeCounts(f)
		if a == nil || h == nil {
			return [2]int{-1, -1}
		}
		return [2]int{a.Timeouts, h.Timeouts}
	}

	// The first run sees the break: 3 and 1 used.
	first := poller("100")
	first.collegeCounts(feed(live, 2, 3, 1))
	first.collegeCounts(feed("STATUS_HALFTIME", 2, 3, 1))

	// A restart in the 3rd quarter, the home side has taken one since.
	if got := left(poller("100"), feed(live, 3, 3, 2)); got != [2]int{3, 2} {
		t.Errorf("restart in the 3rd: %v, want [3 2]", got)
	}
	// Another game's totals are not borrowed.
	if got := left(poller("200"), feed(live, 3, 3, 2)); got != [2]int{-1, -1} {
		t.Errorf("other game: %v, want no circles", got)
	}
	// Totals saved while the half was still in play can be short: not used.
	partial := poller("300")
	partial.collegeCounts(feed(live, 2, 1, 0))
	if got := left(poller("300"), feed(live, 3, 3, 2)); got != [2]int{-1, -1} {
		t.Errorf("unfinished first half: %v, want no circles", got)
	}
	// A standalone check (Once) writes nothing.
	once := poller("400")
	once.Once = true
	once.collegeCounts(feed("STATUS_HALFTIME", 2, 3, 1))
	if got := left(poller("400"), feed(live, 3, 3, 2)); got != [2]int{-1, -1} {
		t.Errorf("Once saved: %v", got)
	}
}

func TestStatusEndOfGameRow(t *testing.T) {
	for name, c := range map[string]struct {
		sport, typ, state string
		want              bool
	}{
		"cfb End of Game, status still in": {"cfb", "End of Game", "in", true},
		"nfl End of Game, status still in": {"nfl", "End of Game", "in", true},
		"cfb End of Regulation":            {"cfb", "End of Regulation", "in", false},
		"cfb End Period":                   {"cfb", "End Period", "in", false},
		"cfb ordinary play":                {"cfb", "Rush", "in", false},
		"nba End of Game":                  {"nba", "End of Game", "in", false},
	} {
		data := espn.Data{"header": espn.Data{"competitions": []any{espn.Data{
			"status": espn.Data{"displayClock": "0:00", "period": json.Number("4"),
				"type": espn.Data{"state": c.state, "name": "STATUS_IN_PROGRESS", "shortDetail": "0:00 - 4th"}},
		}}}}
		play := espn.Data{"id": "1", "type": espn.Data{"text": c.typ}, "wallclock": "2026-10-17T23:10:41Z",
			"period": espn.Data{"number": json.Number("4")}, "clock": espn.Data{"displayValue": "0:00"}}
		var got GameStatus
		p := &Poller{Sport: c.sport, State: &State{GameID: "1"}}
		p.StatusSink = StatusFunc(func(s GameStatus) { got = s })
		f := p.newFeed(data, []espn.Data{play}, false)
		p.publishStatus(f)
		if got.Final != c.want {
			t.Errorf("%s: Final = %v, want %v", name, got.Final, c.want)
		}
		if c.want && (got.Detail != "Final" || got.State != "in" || f.Finished) {
			t.Errorf("%s: detail %q, state %q, feed finished %v", name, got.Detail, got.State, f.Finished)
		}
	}
}

// Plays shaped like ESPN's: college basketball posts no timeout play for a
// charged coach's challenge (its type reads "Overturned" when the text says
// "Upheld"); the NBA posts the team's Full Timeout beside it at the same clock.
func TestTimeoutsTakenChallenges(t *testing.T) {
	play := func(typ, text, team, clock string) espn.Data {
		return espn.Data{"type": espn.Data{"text": typ}, "text": text, "team": espn.Data{"id": team},
			"period": espn.Data{"number": json.Number("2")}, "clock": espn.Data{"displayValue": clock}}
	}
	college := []espn.Data{
		play("ShortTimeOut", "Florida 30 second timeout", "57", "12:00"),
		play("OfficialTVTimeOut", "Official TV Timeout", "", "11:00"),
		play("Coach's Challenge (Overturned)", "Florida Coach's Challenge (Upheld) Florida charged with a timeout", "57", "9:00"),
		play("Coach's Challenge (Stands)", "Florida Coach's Challenge (Overturned) Florida retains its timeout", "57", "5:00"),
	}
	if got := timeoutsTaken(college, "57"); got != 2 {
		t.Errorf("college: %d taken, want 2 (a timeout and a charged challenge)", got)
	}
	nba := []espn.Data{
		play("Full Timeout", "Raptors Full timeout", "28", "11:26"),
		play("Coach's Challenge (Stands)", "(11:26) [Raptors] COACH'S CHALLENGE (CALL STANDS) [Raptors] charged with a timeout", "28", "11:26"),
	}
	if got := timeoutsTaken(nba, "28"); got != 1 {
		t.Errorf("nba: %d taken, want 1 (the challenge shares its timeout play)", got)
	}
	if got := timeoutsTaken(append(nba[:1:1], play("Coach's Challenge (Stands)", "charged with a timeout", "28", "9:00")), "28"); got != 2 {
		t.Errorf("a challenge at another clock: %d taken, want 2", got)
	}
}

func TestRecheckPublishesStatusOnly(t *testing.T) {
	data := espn.Data{"header": espn.Data{"competitions": []any{espn.Data{
		"status": espn.Data{"type": espn.Data{"state": "post", "name": "STATUS_FINAL", "shortDetail": "Final"}},
	}}}}
	var got []GameStatus
	st := &State{GameID: "7"}
	p := &Poller{Sport: "nfl", State: st,
		Fetch:      func(context.Context) (espn.Data, error) { return data, nil },
		StatusSink: StatusFunc(func(s GameStatus) { got = append(got, s) })}
	p.Recheck(context.Background())
	if len(got) != 1 || !got[0].Final || got[0].State != "post" {
		t.Errorf("published %+v, want one final status", got)
	}
	if len(st.SentIDs) != 0 || st.LastPlayID != nil {
		t.Errorf("state changed: %+v", st)
	}
	p.Fetch = func(context.Context) (espn.Data, error) { return nil, errors.New("down") }
	p.Recheck(context.Background())
	if len(got) != 1 {
		t.Errorf("a failed fetch published a status")
	}
}

func TestNBAOffensiveFoulsAreNotTeamFouls(t *testing.T) {
	// OKC @ SA, 1st quarter: OKC had three personal fouls and an offensive
	// foul; ESPN's teamFoulsCurrent said 4, the arena board 3.
	play := func(team, typ string, period int) espn.Data {
		return espn.Data{"team": map[string]any{"id": team}, "type": map[string]any{"text": typ}, "period": map[string]any{"number": json.Number(strconv.Itoa(period))}}
	}
	plays := []espn.Data{
		play("1", "Shooting Foul", 1), play("1", "Offensive Foul", 1), play("1", "Offensive Charge", 1),
		play("1", "Offensive Foul", 0), play("2", "Offensive Foul", 1), play("1", "Offensive Foul Turnover", 1),
	}
	c := &TeamCounts{Fouls: 4}
	dropOffensiveFouls(c, espn.Data{"id": "1"}, plays, 1)
	if c.Fouls != 2 {
		t.Errorf("fouls %d, want 2 (two offensive fouls by team 1 in period 1)", c.Fouls)
	}
	dropOffensiveFouls(nil, espn.Data{"id": "1"}, plays, 1) // no counts: nothing to do
	z := &TeamCounts{Fouls: 1}
	dropOffensiveFouls(z, espn.Data{"id": "1"}, plays, 1)
	if z.Fouls != 0 {
		t.Errorf("fouls %d, want 0 and never negative", z.Fouls)
	}
}

func TestProTimeoutRowIsSevenCircles(t *testing.T) {
	// PHX @ POR and SAC @ LAC, 2026-10-21: ESPN cuts timeoutsRemaining to 4 by
	// the end of the 3rd. LAC had taken two, so remaining plus taken was 6.
	c := &TeamCounts{Timeouts: 4, TimeoutSlots: 6}
	raiseTimeoutSlots(c)
	capTimeouts(c, espn.Data{"timeoutsUsed": json.Number("0")}, fourthQuarterTimeouts, false)
	if c.Timeouts != 4 || c.TimeoutSlots != 7 {
		t.Errorf("got %+v, want 4 filled of 7", *c)
	}
	// A team that took all seven already has no more than the row.
	d := &TeamCounts{Timeouts: 0, TimeoutSlots: 7}
	raiseTimeoutSlots(d)
	if d.TimeoutSlots != 7 {
		t.Errorf("slots %d, want 7", d.TimeoutSlots)
	}
	raiseTimeoutSlots(nil)
}

func TestNBAFoulsFromFoulsToGive(t *testing.T) {
	comp := func(toGive any) espn.Data {
		f := map[string]any{"teamFoulsCurrent": json.Number("4")}
		if toGive != nil {
			f["foulsToGive"] = json.Number(toGive.(string))
		}
		return espn.Data{"id": "1", "fouls": espn.Data(f)}
	}
	plays := []espn.Data{{"team": map[string]any{"id": "1"}, "type": map[string]any{"text": "Offensive Foul"}, "period": map[string]any{"number": json.Number("3")}}}
	for _, c := range []struct {
		name   string
		toGive any
		fouls  int // ESPN's teamFoulsCurrent
		want   int
	}{
		{"SA, 3rd: raw 4, one to give", "1", 4, 3},
		{"plays disagree: ESPN's count wins", "2", 4, 2},
		{"none yet", "4", 1, 0},
		{"in the bonus: plays less the offensive foul", "0", 6, 5},
		{"no foulsToGive: plays less the offensive foul", nil, 4, 3},
	} {
		tc := &TeamCounts{Fouls: c.fouls}
		nbaFouls(tc, comp(c.toGive), plays, 3)
		if tc.Fouls != c.want {
			t.Errorf("%s: got %d, want %d", c.name, tc.Fouls, c.want)
		}
	}
	nbaFouls(nil, comp("1"), plays, 3)
}

func TestNBACountsFromPlaysWhenESPNHasNone(t *testing.T) {
	// CLE @ PHI on 2026-10-22: no counts, then 0 left and 0 used for both.
	play := func(team, typ, text string, period int, clock string) espn.Data {
		return espn.Data{
			"team": map[string]any{"id": team}, "type": map[string]any{"text": typ}, "text": text,
			"period": map[string]any{"number": json.Number(strconv.Itoa(period))},
			"clock":  map[string]any{"displayValue": clock},
		}
	}
	plays := []espn.Data{
		play("1", "Personal Foul", "", 1, "9:00"), play("1", "Shooting Foul", "", 1, "8:00"),
		play("1", "Offensive Foul", "", 1, "7:00"), play("1", "Technical Foul", "", 1, "6:30"),
		play("1", "Offensive Foul Turnover", "", 1, "7:00"),
		play("1", "Personal Foul", "", 1, "6:00"), play("1", "Loose Ball Foul", "", 1, "5:00"),
		play("1", "Full timeout", "", 1, "4:00"), play("1", "Full timeout", "", 1, "3:00"),
		play("1", "Coach's Challenge (Overturned)", "[A] retain their timeout", 1, "3:00"),
		play("2", "Personal Foul", "", 1, "2:00"),
	}
	zero := func(id string) espn.Data {
		return espn.Data{"id": id, "timeoutsRemaining": json.Number("0"), "timeoutsUsed": json.Number("0")}
	}
	if espnCountsUsable(zero("1"), zero("2"), plays) || espnCountsUsable(espn.Data{"id": "1"}, zero("2"), plays) {
		t.Error("0 left that the plays do not back up, or no counts, should not be usable")
	}
	real := func(id string) espn.Data {
		return espn.Data{"id": id, "timeoutsRemaining": json.Number("5"), "timeoutsUsed": json.Number("2")}
	}
	if !espnCountsUsable(real("1"), real("2"), plays) || !espnCountsUsable(nil, nil, plays) {
		t.Error("real counts, or no competitors, should be usable")
	}

	a := teamCounts(countsFromPlays(espn.Data{"id": "1"}, espn.Data{"id": "2"}, plays, 1), plays)
	nbaFouls(a, countsFromPlays(espn.Data{"id": "1"}, espn.Data{"id": "2"}, plays, 1), plays, 1)
	// 4 team fouls (personal, shooting, personal, loose ball); the offensive
	// foul and the technical are not counted. 2 timeouts, one given back.
	if a.Fouls != 4 || a.Timeouts != 6 || a.Bonus != "" {
		t.Errorf("team 1: %+v", *a)
	}
	b := countsFromPlays(espn.Data{"id": "2"}, espn.Data{"id": "1"}, plays, 1)
	bc := teamCounts(b, plays)
	nbaFouls(bc, b, plays, 1)
	if bc.Fouls != 1 || bc.Bonus != "double" {
		t.Errorf("team 2 should be in the bonus with team 1 at four fouls: %+v", *bc)
	}
	if countsFromPlays(nil, nil, plays, 1) != nil {
		t.Error("nil competitor")
	}
}

func TestCatchUpScore(t *testing.T) {
	build := func(final bool, away, home string) (espn.Data, []espn.Data) {
		comp := func(side, score string) espn.Data {
			return espn.Data{"homeAway": side, "score": score, "team": espn.Data{"abbreviation": side}}
		}
		name := "STATUS_IN_PROGRESS"
		if final {
			name = "STATUS_FINAL"
		}
		data := espn.Data{"header": espn.Data{"competitions": []any{espn.Data{
			"competitors": []any{comp("away", away), comp("home", home)},
			"status":      espn.Data{"type": espn.Data{"name": name}},
		}}}}
		plays := []espn.Data{
			{"id": "1", "awayScore": json.Number("17"), "homeScore": json.Number("17")},
			{"id": "2", "awayScore": json.Number("17"), "homeScore": json.Number("20")},
			{"id": "3"},
		}
		return data, plays
	}
	p := &Poller{Sport: "nfl"}

	data, plays := build(true, "17", "17")
	if !catchUpScore("nfl", data, plays) {
		t.Fatal("a final with scores behind the plays was not caught up")
	}
	if f := p.newFeed(data, plays, true); f.Away.Score != "17" || f.Home.Score != "20" {
		t.Errorf("scores %s-%s, want 17-20", f.Away.Score, f.Home.Score)
	}

	for name, c := range map[string]struct {
		sport      string
		final      bool
		away, home string
	}{
		"already current": {"nfl", true, "17", "20"},
		"ahead of plays":  {"nfl", true, "17", "23"},
		"not final":       {"nfl", false, "17", "17"},
		"other sport":     {"nba", true, "17", "17"},
	} {
		data, plays := build(c.final, c.away, c.home)
		if catchUpScore(c.sport, data, plays) {
			t.Errorf("%s: scores were changed", name)
		}
	}
}

func TestWithRetainedTimeouts(t *testing.T) {
	// ESPN keeps a retained timeout charged: 1 used, 6 left, though the
	// challenge was overturned (CHA @ BKN, 2026-10-21: 6 left in the 3rd with
	// none really taken).
	play := func(team, typ, text, clock string) espn.Data {
		return espn.Data{
			"team": map[string]any{"id": team}, "type": map[string]any{"text": typ}, "text": text,
			"period": map[string]any{"number": json.Number("1")},
			"clock":  map[string]any{"displayValue": clock},
		}
	}
	plays := []espn.Data{
		play("1", "Full timeout", "", "2:37"),
		play("1", "Coach's Challenge (Overturned)", "[A] retain their timeout", "2:37"),
		play("2", "Full timeout", "", "5:00"),
		play("2", "Coach's Challenge (Overturned)", "[B] retain their timeout", "1:00"), // no timeout beside it
	}
	comp := func(id string) espn.Data {
		return espn.Data{"id": id, "timeoutsRemaining": json.Number("6"), "timeoutsUsed": json.Number("1")}
	}
	got := withRetainedTimeouts(comp("1"), plays, 1)
	if got["timeoutsRemaining"] != json.Number("7") || got["timeoutsUsed"] != json.Number("0") {
		t.Errorf("retained: remaining %v used %v, want 7 and 0", got["timeoutsRemaining"], got["timeoutsUsed"])
	}
	if orig := comp("1"); orig["timeoutsRemaining"] != json.Number("6") {
		t.Error("the competitor in the feed was changed")
	}
	if other := withRetainedTimeouts(comp("2"), plays, 1); other["timeoutsRemaining"] != json.Number("6") {
		t.Errorf("a challenge with no timeout beside it should leave ESPN's count: %v", other["timeoutsRemaining"])
	}
	if withRetainedTimeouts(nil, plays, 1) != nil {
		t.Error("nil competitor")
	}
}

func TestRetainedTimeoutInOvertime(t *testing.T) {
	// BKN @ BOS on 2026-10-27, 5th period: BKN had used all 7 in regulation,
	// called a timeout, kept it on a challenge and called another. ESPN said
	// 2 used, 0 left; the team really has 1 of its 2 overtime timeouts left.
	play := func(team, typ, text string, period int, clock string) espn.Data {
		return espn.Data{
			"team": map[string]any{"id": team}, "type": map[string]any{"text": typ}, "text": text,
			"period": map[string]any{"number": json.Number(strconv.Itoa(period))},
			"clock":  map[string]any{"displayValue": clock},
		}
	}
	var plays []espn.Data
	for i := 0; i < 7; i++ {
		plays = append(plays, play("17", "Full timeout", "", 1+i/3, strconv.Itoa(10-i)+":00"))
	}
	plays = append(plays,
		play("17", "Full timeout", "", 5, "0:04.9"),
		play("17", "Coach's Challenge (Overturned)", "[Nets] retain their timeout", 5, "0:04.9"),
		play("17", "Full timeout", "", 5, "0:03.0"),
	)
	comp := espn.Data{"id": "17", "timeoutsRemaining": json.Number("0"), "timeoutsUsed": json.Number("2")}
	got := withRetainedTimeouts(comp, plays, 5)
	tc := &TeamCounts{Timeouts: int(mustInt(t, got["timeoutsRemaining"])), TimeoutSlots: overtimeTimeouts}
	capTimeouts(tc, got, overtimeTimeouts, true)
	if tc.Timeouts != 1 {
		t.Errorf("overtime, one kept: %d left, want 1", tc.Timeouts)
	}
	// A retained challenge in regulation leaves overtime to ESPN's fresh count.
	reg := withRetainedTimeouts(espn.Data{"id": "17", "timeoutsRemaining": json.Number("2"), "timeoutsUsed": json.Number("0")}, plays[:7], 5)
	if reg["timeoutsRemaining"] != json.Number("2") {
		t.Errorf("no overtime retain should keep ESPN's count: %v", reg["timeoutsRemaining"])
	}
}

func mustInt(t *testing.T, v any) int64 {
	t.Helper()
	n, ok := espn.Int64(v)
	if !ok {
		t.Fatalf("not a number: %v", v)
	}
	return n
}

func TestCollegeOvertimeFromPlays(t *testing.T) {
	team := func(side, loc, abbr string, used int) espn.Data {
		return espn.Data{"homeAway": side, "timeoutsUsed": json.Number(strconv.Itoa(used)),
			"team": espn.Data{"location": loc, "abbreviation": abbr}}
	}
	play := func(period int, text string) espn.Data {
		return espn.Data{"type": espn.Data{"text": "Timeout"}, "text": text,
			"period": espn.Data{"number": json.Number(strconv.Itoa(period))}}
	}
	away, home := team("away", "Tulane", "TULN", 5), team("home", "Charlotte", "CLT", 4)
	feed := func(plays ...espn.Data) *Feed {
		return &Feed{Plays: plays, Data: espn.Data{
			"header": espn.Data{"competitions": []any{espn.Data{
				"competitors": []any{away, home},
				"status": espn.Data{"period": json.Number("5"),
					"type": espn.Data{"state": "in", "name": "STATUS_IN_PROGRESS"}},
			}}},
		}}
	}
	left := func(f *Feed) [2]int {
		a, h := (&Poller{State: &State{GameID: "1"}}).collegeCounts(f)
		if a == nil || h == nil {
			return [2]int{-1, -1}
		}
		return [2]int{a.Timeouts, h.Timeouts}
	}
	// Joined inside the overtime: the period's timeout rows give the count, and
	// the regulation ones do not.
	got := left(feed(play(4, "Timeout Tulane, clock 00:02"), play(5, "Timeout Tulane, clock 15:00")))
	if got != [2]int{0, 1} {
		t.Errorf("one overtime timeout: %v, want [0 1]", got)
	}
	if got := left(feed(play(4, "Timeout Tulane, clock 00:02"))); got != [2]int{1, 1} {
		t.Errorf("none yet: %v, want [1 1]", got)
	}
	// A row naming neither team is no basis for a count.
	if got := left(feed(play(5, "Timeout Somewhere, clock 15:00"))); got != [2]int{-1, -1} {
		t.Errorf("unknown team: %v, want no circles", got)
	}
}

// ESPN's cbb competitors keep a fouls block at 0 all game; the plays have the
// fouls (OAK @ MICH on 2026-11-02).
func TestCollegeFoulsFromPlays(t *testing.T) {
	comp := func(side, id string) espn.Data {
		return espn.Data{"homeAway": side, "id": id, "timeoutsRemaining": json.Number("0"),
			"fouls": espn.Data{"teamFouls": json.Number("0"), "teamFoulsCurrent": json.Number("0"),
				"foulsToGive": json.Number("0"), "bonusState": "NONE"}}
	}
	foul := func(period int, team, typ string) espn.Data {
		return espn.Data{"type": espn.Data{"text": typ}, "team": espn.Data{"id": team},
			"period": espn.Data{"number": json.Number(strconv.Itoa(period))}}
	}
	var plays []espn.Data
	add := func(n, period int, team, typ string) {
		for range n {
			plays = append(plays, foul(period, team, typ))
		}
	}
	add(9, 1, "2473", "PersonalFoul") // OAK, first half
	add(8, 1, "130", "PersonalFoul")  // MICH, first half
	add(1, 1, "130", "Technical Foul")
	add(2, 2, "2473", "PersonalFoul")
	add(2, 2, "130", "PersonalFoul")
	feed := func(period int) *Feed {
		return &Feed{Plays: plays, Data: espn.Data{
			"header": espn.Data{"competitions": []any{espn.Data{
				"competitors": []any{comp("away", "2473"), comp("home", "130")},
				"status": espn.Data{"period": json.Number(strconv.Itoa(period)),
					"type": espn.Data{"state": "in", "name": "STATUS_IN_PROGRESS"}},
			}}},
		}}
	}
	away, home := basketballCounts("cbb", feed(1))
	if away.Fouls != 9 || home.Fouls != 8 || away.Bonus != "single" || home.Bonus != "single" {
		t.Errorf("first half: away %+v home %+v, want 9 and 8 fouls and both in the one-and-one", away, home)
	}
	away, home = basketballCounts("cbb", feed(2))
	if away.Fouls != 2 || home.Fouls != 2 || away.Bonus != "" || home.Bonus != "" {
		t.Errorf("second half: away %+v home %+v, want 2 and 2 and no bonus", away, home)
	}
	add(8, 2, "2473", "PersonalFoul") // OAK now 10 in the half
	away, home = basketballCounts("cbb", feed(3))
	if away.Fouls != 10 || home.Bonus != "double" {
		t.Errorf("overtime counts with the second half: away %+v home %+v", away, home)
	}
}
