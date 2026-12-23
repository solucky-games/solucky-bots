// Package brain is how a cat thinks: its settings, when it plays next and what
// it bets. Nothing here touches the chain.
package brain

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/solucky-games/solucky-bots/internal/chain"
)

const (
	// MinBet is the least the roulette takes, and a ticket costs TicketPrice.
	MinBet      = 10
	TicketPrice = 100
)

// Strategy is a cat's settings. web/app/utils/api.ts says what each one means.
type Strategy struct {
	EveryMinutes  int     `json:"everyMinutes"`
	Bet           string  `json:"bet"`
	Numbers       []int   `json:"numbers"`
	Count         int     `json:"count"`
	Section       string  `json:"section"`
	Stake         int     `json:"stake"`
	StakePercent  float64 `json:"stakePercent"`
	Progression   string  `json:"progression"`
	HourlyTickets int     `json:"hourlyTickets"`
	DailyTickets  int     `json:"dailyTickets"`
	Guesses       int     `json:"guesses"`
	StopLoss      int     `json:"stopLoss"`
	TakeProfit    int     `json:"takeProfit"`
	FromHour      int     `json:"fromHour"`
	ToHour        int     `json:"toHour"`
}

var (
	bets         = []string{"numbers", "random", "section", "hot", "cold"}
	progressions = []string{"flat", "martingale", "paroli"}
	// sections of the table. 0 is in none of them.
	sections = map[string]func(n int) bool{
		"red":    func(n int) bool { return n%2 == 1 },
		"black":  func(n int) bool { return n%2 == 0 },
		"low":    func(n int) bool { return n < 50 },
		"high":   func(n int) bool { return n >= 50 },
		"first":  func(n int) bool { return n <= 33 },
		"middle": func(n int) bool { return n > 33 && n <= 66 },
		"last":   func(n int) bool { return n > 66 },
	}
)

// Limit brings settings within what the farm allows, and says what it changed.
// Every strategy goes through here before it is saved, whoever wrote it.
func Limit(s Strategy) (Strategy, []string) {
	notes := []string{}
	clamp := func(value *int, low, high int, note string) {
		if was := *value; was < low || was > high {
			*value = min(max(was, low), high)
			if note != "" {
				notes = append(notes, note)
			}
		}
	}
	stake, count := "", "" // Not worth a word when it never plays the roulette.
	if s.EveryMinutes != 0 {
		stake, count = "A roulette bet is 10 to 1,000 chips.", "A cat covers 1 to 50 numbers."
		clamp(&s.EveryMinutes, 5, 1_440, "A cat bets on the roulette every 5 minutes at most, and at least once a day.")
	}
	clamp(&s.Stake, MinBet, 1_000, stake)
	clamp(&s.Count, 1, 50, count)
	clamp(&s.HourlyTickets, 0, 24, "There are 24 hourly draws a day, one ticket each.")
	clamp(&s.DailyTickets, 0, 5, "A cat buys 5 daily tickets a day at most.")
	clamp(&s.Guesses, 0, 1, "A cat takes one guess a day at most.")
	clamp(&s.StopLoss, 0, 100, "A stop-loss is 100% at most.")
	clamp(&s.TakeProfit, 0, 1_000, "A take-profit is 1,000% at most.")
	s.FromHour, s.ToHour = hour(s.FromHour), hour(s.ToHour)
	if !(s.StakePercent >= 0 && s.StakePercent <= 25) { // Also catches NaN.
		s.StakePercent = 25
		notes = append(notes, "A bet is 25% of a cat's chips at most.")
	}
	s.StakePercent = math.Round(s.StakePercent*10) / 10
	if !slices.Contains(bets, s.Bet) {
		s.Bet = "random"
	}
	if !slices.Contains(progressions, s.Progression) {
		s.Progression = "flat"
	}
	if sections[s.Section] == nil {
		s.Section = "black"
	}
	numbers := slices.DeleteFunc(slices.Clone(s.Numbers), func(n int) bool { return n < 0 || n > 99 })
	slices.Sort(numbers)
	numbers = slices.Compact(numbers)
	if len(numbers) > 50 {
		numbers = numbers[:50]
		notes = append(notes, "A cat covers 1 to 50 numbers.")
	}
	s.Numbers = append([]int{}, numbers...) // Never null in JSON.
	if s.Bet == "numbers" && len(s.Numbers) == 0 {
		s.Bet = "random"
		notes = append(notes, "It has no numbers to bet on, so it picks random ones.")
	}
	if s.EveryMinutes == 0 && s.HourlyTickets == 0 && s.DailyTickets == 0 && s.Guesses == 0 {
		s.EveryMinutes = 20
		notes = append(notes, "Every cat plays something: this one bets on the roulette every 20 minutes.")
	}
	return s, slices.Compact(notes)
}

func hour(h int) int { return ((h % 24) + 24) % 24 }

// covers is how many numbers each roulette bet is on.
func (s Strategy) covers() int {
	switch s.Bet {
	case "numbers":
		return len(s.Numbers)
	case "section":
		return len(section(s.Section))
	}
	return s.Count
}

func section(name string) (numbers []int) {
	for n := 1; n <= 99; n++ {
		if sections[name](n) {
			numbers = append(numbers, n)
		}
	}
	return numbers
}

// Risk is how boldly a cat plays. It also dresses the cat.
func (s Strategy) Risk() string {
	switch {
	case s.Guesses > 0 || s.EveryMinutes > 0 && s.covers() <= 3:
		return "moon"
	case s.EveryMinutes == 0:
		return "lucky"
	case s.StakePercent >= 3 || s.Stake >= 50 || s.Progression != "flat":
		return "tom"
	case s.StakePercent >= 1.5 || s.Stake >= 20 || s.EveryMinutes < 20:
		return "alley"
	}
	return "couch"
}

// About says in words what the settings do. It is a cat's public description:
// what its owner wrote stays private.
func (s Strategy) About() string {
	var about []string
	if s.EveryMinutes > 0 {
		stake := fmt.Sprintf("%d chips", s.Stake)
		if s.StakePercent > 0 {
			stake = fmt.Sprintf("%s%% of its chips", strconv.FormatFloat(s.StakePercent, 'f', -1, 64))
			if s.Stake > MinBet {
				stake += fmt.Sprintf(" (at least %d)", s.Stake)
			}
		}
		pace := plural(s.EveryMinutes, "minute")
		if s.EveryMinutes%60 == 0 {
			pace = plural(s.EveryMinutes/60, "hour")
		}
		line := fmt.Sprintf("Bets %s on %s every %s", stake, s.target(), strings.TrimPrefix(pace, "1 "))
		switch s.Progression {
		case "martingale":
			line += ", and doubles after a loss"
		case "paroli":
			line += ", and doubles after a win"
		}
		about = append(about, line+".")
	}
	var tickets []string
	if s.DailyTickets > 0 {
		tickets = append(tickets, fmt.Sprintf("%d daily", s.DailyTickets))
	}
	if s.HourlyTickets > 0 {
		tickets = append(tickets, fmt.Sprintf("%d hourly", len(s.draws())))
	}
	if len(tickets) > 0 {
		unit := "tickets"
		if s.DailyTickets+s.HourlyTickets == 1 {
			unit = "ticket"
		}
		about = append(about, fmt.Sprintf("Buys %s lottery %s a day.", strings.Join(tickets, " and "), unit))
	}
	if s.Guesses > 0 {
		about = append(about, "Takes a 1 in 21 million guess once a day.")
	}
	var rests []string
	if s.StopLoss > 0 {
		rests = append(rests, fmt.Sprintf("losing %d%%", s.StopLoss))
	}
	if s.TakeProfit > 0 {
		rests = append(rests, fmt.Sprintf("winning %d%%", s.TakeProfit))
	}
	if len(rests) > 0 {
		about = append(about, fmt.Sprintf("Rests until tomorrow after %s in a day.", strings.Join(rests, " or ")))
	}
	if s.FromHour != s.ToHour {
		about = append(about, fmt.Sprintf("Plays from %d:00 to %d:00 UTC.", s.FromHour, s.ToHour))
	}
	return strings.Join(about, " ")
}

func (s Strategy) target() string {
	switch s.Bet {
	case "numbers":
		return list(s.Numbers)
	case "section":
		return map[string]string{
			"red": "red", "black": "black", "low": "the low half", "high": "the high half",
			"first": "the first third", "middle": "the middle third", "last": "the last third",
		}[s.Section]
	case "hot":
		return strings.Replace("the "+plural(s.Count, "number"), " 1 ", " ", 1) + " drawn most often lately"
	case "cold":
		return strings.Replace("the "+plural(s.Count, "number"), " 1 ", " ", 1) + " drawn least often lately"
	}
	return plural(s.Count, "random number")
}

func list(numbers []int) string {
	if len(numbers) == 1 {
		return fmt.Sprintf("number %d", numbers[0])
	}
	if len(numbers) > 6 {
		return fmt.Sprintf("%d numbers of its own", len(numbers))
	}
	words := make([]string, len(numbers))
	for i, n := range numbers {
		words[i] = strconv.Itoa(n)
	}
	last := len(words) - 1
	return "numbers " + strings.Join(words[:last], ", ") + " and " + words[last]
}

func plural(n int, unit string) string {
	if n == 1 {
		return "1 " + unit
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

// Wager is a roulette bet: its numbers, in words too, and its chips.
type Wager struct {
	Numbers []int
	Words   string
	Chips   int64
}

// Wager picks a bet for a cat with that many chips to play. losses and wins
// are its last results in a row, and drawn is how often each number came up
// lately. It bets no chips when it cannot afford the table.
func (s Strategy) Wager(chips int64, losses, wins int, drawn [100]int, rng *rand.Rand) Wager {
	w := Wager{Words: s.target()}
	switch s.Bet {
	case "numbers":
		w.Numbers = s.Numbers
	case "section":
		w.Numbers = section(s.Section)
	default:
		w.Numbers = rng.Perm(100) // Also breaks the ties between numbers drawn as often.
		order := 0
		switch s.Bet {
		case "hot":
			order, w.Words = -1, plural(s.Count, "hot number")
		case "cold":
			order, w.Words = 1, plural(s.Count, "cold number")
		}
		slices.SortStableFunc(w.Numbers, func(a, b int) int { return order * (drawn[a] - drawn[b]) })
		w.Numbers = w.Numbers[:s.Count]
		slices.Sort(w.Numbers)
		if s.Count == 1 {
			w.Words = list(w.Numbers)
		}
	}
	if chips < MinBet {
		return w
	}
	stake := max(int64(s.Stake), int64(float64(chips)*s.StakePercent/100))
	switch s.Progression {
	case "martingale":
		stake <<= min(losses, 6)
	case "paroli":
		stake <<= wins % 4 // Three doublings, then it starts over.
	}
	// Never more than a quarter of its chips, whatever its settings say.
	w.Chips = max(min(stake, chips/4), MinBet)
	return w
}

// Next is a cat's first play after a time. The same cat and settings always
// give the same times, so a restart changes nothing. Each game has its own
// seconds: two never fall on the same one.
func (s Strategy) Next(cat, after int64) (game chain.Kind, at int64) {
	at = math.MaxInt64
	consider := func(kind chain.Kind, t int64) {
		if t > after && t < at {
			game, at = kind, t
		}
	}
	const day = 86_400
	// Its habits: fixed random numbers, one for each game.
	habit := rand.New(rand.NewPCG(uint64(cat), 0x501cc1))
	minute, second, hourly, daily, guess := habit.Int64N(1_440), habit.Int64N(10)*4, habit.Int64N(50), habit.Int64N(1_440), habit.Int64N(1_440)
	open, length := int64(s.FromHour)*3_600, int64(hour(s.ToHour-s.FromHour))*60
	if length == 0 {
		length = 1_440
	}
	if every := int64(s.EveryMinutes) * 60; every > 0 {
		first := minute*60%min(every, length*60) + second + 2
		if length < 1_440 { // It counts from when it last woke up.
			first += (after-open)/day*day + open
		}
		t := first
		if after >= first {
			t += ((after-first)/every + 1) * every
		}
		if !s.active(t) || t >= first+length*60 && length < 1_440 {
			t = first + day
		}
		consider(chain.Roulette, t)
	}
	midnight := after / day * day
	for d := midnight - day; d <= midnight+day; d += day {
		if s.HourlyTickets > 0 {
			for _, draw := range s.draws() {
				consider(chain.Hourly, d+int64(draw)*3_600-3_600+hourly*60+3*60+5)
			}
		}
		if s.DailyTickets > 0 {
			consider(chain.Daily, d+open+daily%length*60+15)
		}
		if s.Guesses > 0 {
			consider(chain.Guess, d+open+guess%length*60+25)
		}
	}
	return game, at
}

// First is what a cat plays when its first chips arrive: right away if it is
// awake, so that its owner has something to watch.
func (s Strategy) First(cat, now int64) (game chain.Kind, at int64) {
	if !s.active(now) {
		return s.Next(cat, now)
	}
	if second := now % 60; second > 40 {
		now += 63 - second // Early in the next minute.
	}
	switch {
	case s.EveryMinutes > 0:
		return chain.Roulette, now
	case s.DailyTickets > 0:
		return chain.Daily, now
	case s.HourlyTickets > 0:
		return chain.Hourly, now
	}
	return chain.Guess, now
}

func (s Strategy) active(t int64) bool {
	h := time.Unix(t, 0).UTC().Hour()
	return hour(h-s.FromHour) < hour(s.ToHour-s.FromHour) || s.FromHour == s.ToHour
}

// draws are the hours of the hourly draws a cat enters, spread over the hours
// it plays. The 20:00 draw is always one of them if it can be, so the cats
// meet there: alone in a draw, a cat only wins back part of its own ticket.
func (s Strategy) draws() (draws []int) {
	var open []int
	for i := 1; i <= 24; i++ {
		h := (20 + i) % 24
		if s.active(int64(hour(h-1)) * 3_600) {
			open = append(open, h)
		}
	}
	n := min(s.HourlyTickets, len(open))
	for k := 1; k <= n; k++ {
		draws = append(draws, open[k*len(open)/n-1])
	}
	return draws
}
