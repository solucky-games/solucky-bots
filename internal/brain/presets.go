package brain

// Preset is a ready-made cat. Alive and Profit come from simulating 500-chip
// cats against the real payouts: the share still playing, and in profit,
// after 7 days.
type Preset struct {
	Name    string
	Tagline string
	Alive   string
	Profit  string
	Strategy
}

func preset(change func(*Strategy)) Strategy {
	s := Strategy{Bet: "random", Count: 10, Section: "black", Stake: MinBet, Progression: "flat", Numbers: []int{}}
	change(&s)
	return s
}

// Presets are the farm's own kinds of cats, one for each level of risk.
var Presets = []Preset{
	{"Couch potato", "Bets like it has all day, because it does.", "51%", "38%", preset(func(s *Strategy) { s.EveryMinutes = 20 })},
	{"Lucky cat", "Waves at the lottery and waits.", "37 to 60%", "31 to 39%", preset(func(s *Strategy) { s.HourlyTickets, s.DailyTickets = 1, 1 })},
	{"Alley cat", "Streetwise. Mostly.", "34%", "23%", preset(func(s *Strategy) { s.EveryMinutes, s.StakePercent = 15, 2 })},
	{"Moon cat", "One number. One dream.", "15%", "15%", preset(func(s *Strategy) { s.EveryMinutes, s.Count = 15, 1 })},
	{"Tomcat", "Has never read a risk warning.", "10%", "5%", preset(func(s *Strategy) { s.EveryMinutes, s.StakePercent = 15, 4 })},
}
