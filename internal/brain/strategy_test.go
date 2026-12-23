package brain

import (
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/solucky-games/solucky-bots/internal/chain"
)

func TestPresets(t *testing.T) {
	for i, risk := range []string{"couch", "lucky", "alley", "moon", "tom"} {
		s, notes := Limit(Presets[i].Strategy)
		if !reflect.DeepEqual(s, Presets[i].Strategy) || len(notes) > 0 {
			t.Errorf("%s is outside the limits: %v", Presets[i].Name, notes)
		}
		if s.Risk() != risk {
			t.Errorf("%s has risk %s, want %s", Presets[i].Name, s.Risk(), risk)
		}
	}
	if got := Presets[1].About(); got != "Buys 1 daily and 1 hourly lottery tickets a day." {
		t.Error(got)
	}
}

func TestLimit(t *testing.T) {
	s, notes := Limit(Strategy{
		EveryMinutes: 1, Bet: "numbers", Numbers: []int{100, 7, -1, 7, 3}, Count: 900, Section: "green", Stake: 1_000_000,
		StakePercent: 90, Progression: "all in", HourlyTickets: 99, DailyTickets: 99, Guesses: 99, StopLoss: -5, TakeProfit: 5_000, FromHour: 25, ToHour: -1,
	})
	want := Strategy{
		EveryMinutes: 5, Bet: "numbers", Numbers: []int{3, 7}, Count: 50, Section: "black", Stake: 1_000,
		StakePercent: 25, Progression: "flat", HourlyTickets: 24, DailyTickets: 5, Guesses: 1, StopLoss: 0, TakeProfit: 1_000, FromHour: 1, ToHour: 23,
	}
	if !reflect.DeepEqual(s, want) || len(notes) == 0 {
		t.Errorf("got %+v\nnotes %v", s, notes)
	}
	// A cat with nothing to play, and no numbers to bet on, still plays.
	if s, _ := Limit(Strategy{Bet: "numbers"}); s.EveryMinutes != 20 || s.Bet != "random" || s.Stake != MinBet || s.Numbers == nil {
		t.Errorf("got %+v", s)
	}
}

// Over a week, every cat plays when and as often as its settings say.
func TestNext(t *testing.T) {
	start := time.Date(2026, 12, 23, 17, 45, 12, 0, time.UTC).Unix()
	const day, week = 86_400, 7 * 86_400
	rng := rand.New(rand.NewPCG(1, 2))
	for cat := range int64(400) {
		s, _ := Limit(Strategy{
			EveryMinutes: rng.IntN(3) * rng.IntN(1_500), HourlyTickets: rng.IntN(25), DailyTickets: rng.IntN(3), Guesses: rng.IntN(2),
			FromHour: rng.IntN(24), ToHour: rng.IntN(24),
		})
		length := (s.ToHour - s.FromHour + 24) % 24
		if length == 0 {
			length = 24
		}
		count, days, last := map[chain.Kind]int{}, map[[2]int64]int{}, int64(0)
		for at, game := start, chain.Kind(0); ; {
			game, at = s.Next(cat, at)
			if at > start+week {
				break
			}
			if !s.active(at) {
				t.Fatalf("cat %d plays %s at %s with hours %d to %d", cat, game, time.Unix(at, 0).UTC(), s.FromHour, s.ToHour)
			}
			if at%60 > 40 {
				t.Fatalf("%s at second %d: too late in the minute", game, at%60)
			}
			count[game]++
			days[[2]int64{int64(game), at / day}]++
			if game == chain.Roulette {
				if gap := at - last; s.FromHour == s.ToHour && last > 0 && gap != int64(s.EveryMinutes)*60 {
					t.Fatalf("bets %d s apart, want every %d minutes", gap, s.EveryMinutes)
				}
				last = at
			}
		}
		for game, want := range map[chain.Kind]int{chain.Hourly: min(s.HourlyTickets, length), chain.Daily: min(s.DailyTickets, 1), chain.Guess: s.Guesses} {
			if count[game] != want*7 {
				t.Errorf("cat %d: %d %s plays in a week, want %d (%+v)", cat, count[game], game, want*7, s)
			}
		}
		if s.EveryMinutes > 0 {
			if least := 7 * max(1, length*60/s.EveryMinutes); count[chain.Roulette] < least || count[chain.Roulette] > least+7 && length < 24 {
				t.Errorf("cat %d: %d bets in a week, want about %d (%+v)", cat, count[chain.Roulette], least, s)
			}
		}
		for at, plays := range days {
			if plays > 1 && chain.Kind(at[0]) != chain.Roulette && chain.Kind(at[0]) != chain.Hourly {
				t.Errorf("cat %d played %s twice on one day", cat, chain.Kind(at[0]))
			}
		}
	}
	// One ticket a day is for the draw at 20:00.
	if draws := (Strategy{HourlyTickets: 1}).draws(); !slices.Equal(draws, []int{20}) {
		t.Errorf("draws %v", draws)
	}
	if draws := (Strategy{HourlyTickets: 3}).draws(); !slices.Equal(draws, []int{4, 12, 20}) {
		t.Errorf("draws %v", draws)
	}
}

func TestWager(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	var drawn [100]int
	drawn[42], drawn[7] = 9, 8
	for name, test := range map[string]struct {
		Strategy
		chips        int64
		losses, wins int
		numbers      []int
		want         int64
	}{
		"flat":                    {Strategy: Strategy{Stake: 20, Count: 5}, chips: 500, want: 20},
		"a share of its chips":    {Strategy: Strategy{Stake: 10, StakePercent: 4, Count: 5}, chips: 1_000, want: 40},
		"at least its stake":      {Strategy: Strategy{Stake: 10, StakePercent: 1, Count: 5}, chips: 500, want: 10},
		"doubles after losses":    {Strategy: Strategy{Stake: 10, Progression: "martingale", Count: 5}, chips: 5_000, losses: 3, want: 80},
		"never over a quarter":    {Strategy: Strategy{Stake: 10, Progression: "martingale", Count: 5}, chips: 400, losses: 50, want: 100},
		"doubles after wins":      {Strategy: Strategy{Stake: 10, Progression: "paroli", Count: 5}, chips: 5_000, wins: 2, want: 40},
		"then starts over":        {Strategy: Strategy{Stake: 10, Progression: "paroli", Count: 5}, chips: 5_000, wins: 4, want: 10},
		"the table's least":       {Strategy: Strategy{Stake: 10, Count: 5}, chips: 12, want: 10},
		"broke":                   {Strategy: Strategy{Stake: 10, Count: 5}, chips: 9, want: 0},
		"hot":                     {Strategy: Strategy{Stake: 10, Bet: "hot", Count: 2}, chips: 500, numbers: []int{7, 42}, want: 10},
		"a third of the table":    {Strategy: Strategy{Stake: 10, Bet: "section", Section: "first"}, chips: 500, numbers: section("first"), want: 10},
		"red is the odd numbers":  {Strategy: Strategy{Stake: 10, Bet: "section", Section: "red"}, chips: 500, numbers: section("red"), want: 10},
		"black leaves out the 0":  {Strategy: Strategy{Stake: 10, Bet: "section", Section: "black"}, chips: 500, numbers: section("black"), want: 10},
		"its own numbers, always": {Strategy: Strategy{Stake: 10, Bet: "numbers", Numbers: []int{0, 99}}, chips: 500, numbers: []int{0, 99}, want: 10},
	} {
		w := test.Strategy.Wager(test.chips, test.losses, test.wins, drawn, rng)
		if w.Chips != test.want {
			t.Errorf("%s: bets %d chips, want %d", name, w.Chips, test.want)
		}
		if test.numbers != nil && !slices.Equal(w.Numbers, test.numbers) {
			t.Errorf("%s: bets on %v, want %v", name, w.Numbers, test.numbers)
		}
		if sorted := slices.Compact(slices.Sorted(slices.Values(w.Numbers))); len(sorted) != len(w.Numbers) || sorted[0] < 0 || sorted[len(sorted)-1] > 99 {
			t.Errorf("%s: odd numbers %v", name, w.Numbers)
		}
	}
	for name, size := range map[string]int{"red": 50, "black": 49, "low": 49, "high": 50, "first": 33, "middle": 33, "last": 33} {
		if got := len(section(name)); got != size {
			t.Errorf("%s has %d numbers, want %d", name, got, size)
		}
	}
	if w := (Strategy{Stake: 10, Bet: "cold", Count: 98}).Wager(500, 0, 0, drawn, rng); slices.Contains(w.Numbers, 42) || slices.Contains(w.Numbers, 7) {
		t.Error("cold picked the hottest numbers")
	}
}
