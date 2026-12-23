package store

import (
	"errors"
	"path/filepath"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/solucky-games/solucky-bots/internal/brain"
	"github.com/solucky-games/solucky-bots/internal/chain"
)

const noon = 20_000*day + day/2

func open(t *testing.T) *Store {
	t.Helper()
	s, err := Open(filepath.Join(t.TempDir(), "farm.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func newCat(owner string, at int64) NewCat {
	return NewCat{
		Owner: owner, Name: "Sir Test", Strategy: brain.Presets[0].Strategy, Starter: true, At: at,
		Address: func(id int64) string { return "wallet-" + strconv.FormatInt(id, 10) }, OwnerStarters: 1, AllStarters: 3,
	}
}

// must fails the test on an error: must(t)(s.Something()).
func must[T any](t *testing.T) func(T, error) T {
	return func(v T, err error) T {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

// play records a roulette bet of 10 chips and its result.
func play(t *testing.T, s *Store, cat Cat, at, payout int64) (Play, Cat) {
	t.Helper()
	p := must[Play](t)(s.Start(t.Context(), Play{
		Cat: cat.Tag, Game: "roulette", Period: uint32(at / 60), Bet: "number 7", Numbers: []int{7}, Stake: 10, Edge: 0.2, At: at, Signature: "sig",
	}, chain.Roulette, at+900))
	p = must[Play](t)(s.Landed(t.Context(), p))
	p, cat, err := s.Settle(t.Context(), p, payout, 7, at+60)
	if err != nil {
		t.Fatal(err)
	}
	return p, cat
}

func TestStartersAreLimited(t *testing.T) {
	s := open(t)
	var given atomic.Int32
	var wg sync.WaitGroup
	for range 8 { // At once: only one may get it.
		wg.Go(func() {
			if _, err := s.Create(t.Context(), newCat("greedy", noon)); err == nil {
				given.Add(1)
			} else if !errors.Is(err, ErrNoStarter) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if given.Load() != 1 {
		t.Errorf("one owner got %d starters in a day", given.Load())
	}
	must[Cat](t)(s.Create(t.Context(), newCat("second", noon)))
	must[Cat](t)(s.Create(t.Context(), newCat("third", noon)))
	if _, err := s.Create(t.Context(), newCat("fourth", noon)); !errors.Is(err, ErrNoStarter) {
		t.Errorf("a fourth starter in a day of three: %v", err)
	}
	must[Cat](t)(s.Create(t.Context(), newCat("greedy", noon+day))) // Tomorrow is another day.
	own := newCat("greedy", noon)
	own.Starter = false
	must[Cat](t)(s.Create(t.Context(), own)) // Cats that bring their own chips are not limited.
}

func TestABetCountsOnce(t *testing.T) {
	s, ctx := open(t), t.Context()
	cat := must[Cat](t)(s.Create(ctx, newCat("owner", noon)))
	grant := must[Transfer](t)(s.StartTransfer(ctx, Transfer{CatID: cat.ID, Kind: "starter", Chips: 500, Lamports: 90, Signature: "a", At: noon}))
	cat = must[Cat](t)(s.FinishTransfer(ctx, grant, true))
	if cat.Status != "playing" || cat.Chips != 500 || cat.Put != 500 {
		t.Fatalf("after its starter: %+v", cat)
	}
	if _, err := s.FinishTransfer(ctx, grant, true); err == nil {
		t.Error("the same starter counted twice")
	}

	p, cat := play(t, s, cat, noon, 980)
	if cat.Chips != 1_470 || cat.Won != 980 || cat.Staked != 10 || cat.Wins != 1 || cat.Best != 980 || p.Status != "won" {
		t.Errorf("after a win: %+v", cat)
	}
	if _, _, err := s.Settle(ctx, p, 980, 7, noon); err == nil {
		t.Error("the same win counted twice")
	}
	// Back less than its stake, as a lottery ticket alone in its draw: a loss.
	if p, cat = play(t, s, cat, noon+120, 6); cat.Chips != 1_466 || cat.Won != 986 || cat.Wins != 1 || p.Status != "lost" {
		t.Errorf("after a part refund: %s %+v", p.Status, cat)
	}
	// A second bet in the same minute would join the first one on-chain.
	if _, err := s.Start(ctx, Play{Cat: cat.Tag, Game: "roulette", Period: uint32(noon / 60), Stake: 10}, chain.Roulette, 0); err == nil {
		t.Error("two bets in one minute")
	}
	// One that never landed can be replaced.
	failed := must[Play](t)(s.Start(ctx, Play{Cat: cat.Tag, Game: "roulette", Period: 1, Stake: 10}, chain.Roulette, 0))
	must[Play](t)(s.Fail(ctx, failed))
	must[Play](t)(s.Start(ctx, Play{Cat: cat.Tag, Game: "roulette", Period: 1, Stake: 10}, chain.Roulette, 0))
	if n := must[int](t)(s.Unsettled(ctx, cat.ID)); n != 1 {
		t.Errorf("%d plays are not over, want 1", n)
	}
}

func TestMove(t *testing.T) {
	s, ctx := open(t), t.Context()
	cat := must[Cat](t)(s.Create(ctx, newCat("owner", noon)))
	if must[bool](t)(s.Move(ctx, cat.ID, "paused", "playing", "broke")) {
		t.Error("paused a cat that was not playing")
	}
	if !must[bool](t)(s.Move(ctx, cat.ID, "retiring", "new", "playing")) {
		t.Error("did not retire a new cat")
	}
}

// Only the cats with money to move wait for it: the broke cats of owners and
// the cats with no starter would fill the list and keep the others out.
func TestWaiting(t *testing.T) {
	s, ctx := open(t), t.Context()
	cat := func(owner string, starter, house bool, status string) int64 {
		c := newCat(owner, noon)
		c.Starter, c.House, c.AllStarters = starter, house, 10
		id := must[Cat](t)(s.Create(ctx, c)).ID
		if status != "new" && !must[bool](t)(s.Move(ctx, id, status, "new")) {
			t.Fatalf("cat %d did not become %s", id, status)
		}
		return id
	}
	cat("broke", true, false, "broke")
	cat("no starter", false, false, "new")
	want := []int64{cat("new", true, false, "new"), cat("retiring", false, false, "retiring"), cat("farm", true, true, "broke")}
	got := []int64{}
	for _, c := range must[[]Cat](t)(s.Waiting(ctx, 200)) {
		got = append(got, c.ID)
	}
	if !slices.Equal(got, want) {
		t.Errorf("waiting: got %v, want %v", got, want)
	}
}

func TestStats(t *testing.T) {
	s, ctx := open(t), t.Context()
	first := must[Cat](t)(s.Create(ctx, newCat("owner", noon)))
	grant := must[Transfer](t)(s.StartTransfer(ctx, Transfer{CatID: first.ID, Kind: "starter", Chips: 500, At: noon}))
	first = must[Cat](t)(s.FinishTransfer(ctx, grant, true))
	payouts := map[int64]int64{100: 980, 400: 98}
	for i := range int64(1_000) { // One bet a minute.
		_, first = play(t, s, first, noon+60*(i+1), payouts[i])
	}
	now := int64(noon + 60*1_100)
	if first.Chips != 500-10_000+1_078 {
		t.Fatalf("it has %d chips", first.Chips)
	}

	h := must[History](t)(s.History(ctx, first, 0, now))
	if n := len(h.Points); n > maxPoints || n < maxPoints/2 {
		t.Errorf("%d points", n)
	}
	last := h.Points[len(h.Points)-1]
	if h.Points[0].Chips != 0 || last.Chips != first.Chips || last.Expected != 300 || last.T != now { // 1,000 bets at 0.2 chips each.
		t.Errorf("from %+v to %+v", h.Points[0], last)
	}
	if !slices.IsSortedFunc(h.Points, func(a, b Point) int { return int(a.T - b.T) }) || len(h.Events) != 1 {
		t.Error("points out of order, or no starter among the events")
	}
	// A later start begins from the chips it had then.
	if h := must[History](t)(s.History(ctx, first, noon+60*501, now)); h.Points[0].Chips != 500-5_000+1_078+10 && h.Points[0].Chips != 500-5_000+1_078 {
		t.Errorf("halfway it had %d chips", h.Points[0].Chips)
	}

	market := must[[]Ranked](t)(s.Market(ctx, "roulette", 0, now))
	if r := market[0]; r.Period.Plays != 1_000 || r.Period.Wins != 2 || r.Period.Won != 1_078 || r.Spark[len(r.Spark)-1] != first.Chips {
		t.Errorf("market: %+v", r)
	}
	if r := must[[]Ranked](t)(s.Market(ctx, "daily", 0, now))[0]; r.Period.Plays != 0 || r.Spark[len(r.Spark)-1] != first.Chips {
		t.Errorf("market of another game: %+v", r)
	}
	race := must[[]Runner](t)(s.Race(ctx, noon, now, 5))
	if points := race[0].Points; points[len(points)-1].Profit != first.Won-first.Staked || len(points) > 99 {
		t.Errorf("race: %d points to %+v", len(points), points[len(points)-1])
	}
	game, err := s.Game(ctx, "roulette", now)
	if err != nil || game.Plays != 1_000 || game.Best.Payout != 980 || len(game.Draws) != 20 || len(game.Days) != 2 {
		t.Errorf("game: %+v, %v", game, err)
	}
	totals, err := s.Totals(ctx, now)
	if err != nil || totals.Cats != 1 || totals.Plays != 1_000 || totals.Best == nil {
		t.Errorf("totals: %+v, %v", totals, err)
	}
	if losses, wins, err := s.Streak(ctx, first.ID); losses != 12 || wins != 0 || err != nil {
		t.Errorf("streak: %d losses, %d wins, %v", losses, wins, err)
	}
}

func TestTexts(t *testing.T) {
	s, ctx := open(t), t.Context()
	taken := 0
	for range 5 {
		if must[bool](t)(s.TakeText(ctx, "a", noon, 3, 4)) {
			taken++
		}
	}
	if taken != 3 || !must[bool](t)(s.TakeText(ctx, "b", noon, 3, 4)) || must[bool](t)(s.TakeText(ctx, "c", noon, 3, 4)) {
		t.Error("the day's limits on texts do not hold")
	}
}
