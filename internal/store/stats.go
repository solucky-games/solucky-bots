package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
)

// Totals sums up the farm.
type Totals struct {
	Cats    int64 `json:"cats"`
	Playing int64 `json:"playing"`
	Broke   int64 `json:"broke"`
	Owners  int64 `json:"owners"`
	Plays   int64 `json:"plays"`
	Staked  int64 `json:"staked"`
	Won     int64 `json:"won"`
	Best    *Play `json:"best"`
}

func (s *Store) Totals(ctx context.Context, now int64) (t Totals, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE status <> 'retired'), count(*) FILTER (WHERE status = 'playing'),
		count(*) FILTER (WHERE status = 'broke'), count(DISTINCT owner), ifnull(sum(plays), 0), ifnull(sum(staked), 0), ifnull(sum(won), 0) FROM cats`).
		Scan(&t.Cats, &t.Playing, &t.Broke, &t.Owners, &t.Plays, &t.Staked, &t.Won)
	if err != nil {
		return t, err
	}
	t.Best, err = s.best(ctx, "", now-day)
	return t, err
}

// best is the biggest win since a time, in one game or all of them.
func (s *Store) best(ctx context.Context, game string, since int64) (*Play, error) {
	where, args := "WHERE p.settled_at > 0 AND p.settled_at >= ? AND p.payout > p.stake", []any{since}
	if game != "" {
		where, args = where+" AND p.game = ?", append(args, game)
	}
	found, err := s.plays(ctx, where+" ORDER BY p.payout DESC, p.id DESC LIMIT 1", args...)
	if err != nil || len(found) == 0 {
		return nil, err
	}
	return &found[0], nil
}

// Point is a cat's chips at a time, and what the odds alone would have left it.
type Point struct {
	T        int64 `json:"t"`
	Chips    int64 `json:"chips"`
	Expected int64 `json:"expected"`
}

// Event is chips that came or left other than by playing.
type Event struct {
	T     int64  `json:"t"`
	Chips int64  `json:"chips"`
	Kind  string `json:"kind"`
}

type History struct {
	Points []Point `json:"points"`
	Events []Event `json:"events"`
}

const maxPoints = 300

// History is how a cat's chips went since a time, in at most 300 points. The
// expected line starts from the chips it had then.
func (s *Store) History(ctx context.Context, cat Cat, since, now int64) (History, error) {
	since = max(since, cat.CreatedAt)
	type step struct {
		Event
		edge float64
	}
	steps, err := collect(ctx, s.db, func(row row, v *step) error {
		return row.Scan(&v.T, &v.Chips, &v.edge, &v.Kind)
	}, `SELECT settled_at, payout - stake, edge, '' FROM plays WHERE cat_id = ?1 AND settled_at >= ?2 AND settled_at > 0
		UNION ALL SELECT at, chips, 0, kind FROM transfers WHERE cat_id = ?1 AND at >= ?2 AND status = 'done' ORDER BY 1`, cat.ID, since)
	if err != nil {
		return History{}, err
	}
	chips := cat.Chips
	for _, v := range steps {
		chips -= v.Chips
	}
	expected := float64(chips)
	h := History{Points: []Point{{since, chips, chips}}, Events: []Event{}}
	bucket := (now-since)/(maxPoints-2) + 1
	for _, v := range steps {
		chips += v.Chips
		if v.Kind == "" {
			expected = max(expected-v.edge, 0)
		} else {
			expected += float64(v.Chips)
			if v.Kind != "fix" {
				h.Events = append(h.Events, v.Event)
			}
		}
		point := Point{v.T, chips, int64(expected + 0.5)}
		// Only the last point of each stretch of time stays.
		if last := &h.Points[len(h.Points)-1]; len(h.Points) > 1 && last.T/bucket == v.T/bucket {
			*last = point
		} else {
			h.Points = append(h.Points, point)
		}
	}
	h.Points = append(h.Points, Point{max(now, h.Points[len(h.Points)-1].T), chips, int64(expected + 0.5)})
	return h, nil
}

// Period is a cat's totals within a stretch of time.
type Period struct {
	Plays  int64 `json:"plays"`
	Wins   int64 `json:"wins"`
	Staked int64 `json:"staked"`
	Won    int64 `json:"won"`
}

// Ranked is a cat in the market.
type Ranked struct {
	Cat
	Rank   int     `json:"rank"`
	Period Period  `json:"period"`
	Spark  []int64 `json:"spark"`
}

const sparkPoints = 24

// Market lists every cat with its totals since a time, in one game or all of
// them, and its chips over that time. It ranks nothing.
func (s *Store) Market(ctx context.Context, game string, since, now int64) ([]Ranked, error) {
	cats, err := s.cats(ctx, "WHERE c.status NOT IN ('new', 'retired')")
	if err != nil {
		return nil, err
	}
	if since == 0 { // All time: since the first cat.
		since = now
		for _, cat := range cats {
			since = min(since, cat.CreatedAt)
		}
	}
	list, at := make([]Ranked, len(cats)), make(map[int64]*Ranked, len(cats))
	for i, cat := range cats {
		list[i] = Ranked{Cat: cat, Spark: make([]int64, sparkPoints)}
		at[cat.ID] = &list[i]
	}
	span := max(now-since, 1)
	type bucket struct {
		cat, index, net int64
		Period
	}
	buckets, err := collect(ctx, s.db, func(row row, b *bucket) error {
		return row.Scan(&b.cat, &b.index, &b.net, &b.Plays, &b.Wins, &b.Staked, &b.Won)
	}, `SELECT cat_id, min((settled_at - ?1) * ?3 / ?2, ?3 - 1), sum(payout - stake), count(*) FILTER (WHERE ?4 IN ('', game)),
			count(*) FILTER (WHERE payout > stake AND ?4 IN ('', game)), ifnull(sum(stake) FILTER (WHERE ?4 IN ('', game)), 0),
			ifnull(sum(payout) FILTER (WHERE ?4 IN ('', game)), 0)
		FROM plays WHERE settled_at > 0 AND settled_at >= ?1 GROUP BY 1, 2
		UNION ALL SELECT cat_id, min((at - ?1) * ?3 / ?2, ?3 - 1), sum(chips), 0, 0, 0, 0 FROM transfers WHERE at >= ?1 AND status = 'done' GROUP BY 1, 2`,
		since, span, sparkPoints, game)
	if err != nil {
		return nil, err
	}
	for _, b := range buckets {
		if r := at[b.cat]; r != nil {
			r.Spark[b.index] += b.net
			r.Period.Plays += b.Plays
			r.Period.Wins += b.Wins
			r.Period.Staked += b.Staked
			r.Period.Won += b.Won
		}
	}
	// From what each stretch changed to the chips at its end, backwards from now.
	for i := range list {
		chips := list[i].Chips
		for j := sparkPoints - 1; j >= 0; j-- {
			change := list[i].Spark[j]
			list[i].Spark[j] = chips
			chips -= change
		}
		// A cat younger than that starts when it was born.
		born := max(0, list[i].CreatedAt-since) * sparkPoints / span
		list[i].Spark = list[i].Spark[min(born, sparkPoints-2):]
	}
	return list, nil
}

// Runner is a cat in the race: its profit since the race began.
type Runner struct {
	Cat    Tag           `json:"cat"`
	Points []ProfitPoint `json:"points"`
}

type ProfitPoint struct {
	T      int64 `json:"t"`
	Profit int64 `json:"profit"`
}

// Race follows the cats that won the most chips since a time.
func (s *Store) Race(ctx context.Context, since, now int64, runners int) ([]Runner, error) {
	top, err := collect(ctx, s.db, func(row row, t *Tag) error {
		return row.Scan(&t.ID, &t.Name, &t.Seed, &t.Risk)
	}, `SELECT c.id, c.name, c.seed, c.risk FROM plays p JOIN cats c ON c.id = p.cat_id
		WHERE p.settled_at > 0 AND p.settled_at >= ? AND c.status <> 'retired' GROUP BY c.id ORDER BY sum(p.payout - p.stake) DESC, c.id LIMIT ?`, since, runners)
	if err != nil {
		return nil, err
	}
	const points = 96
	race, width := []Runner{}, (now-since)/points+1
	for _, cat := range top {
		r := Runner{cat, []ProfitPoint{{since, 0}}}
		steps, err := collect(ctx, s.db, func(row row, p *ProfitPoint) error {
			return row.Scan(&p.T, &p.Profit)
		}, `SELECT max(settled_at), sum(payout - stake) FROM plays WHERE cat_id = ?1 AND settled_at >= ?2 AND settled_at > 0
			GROUP BY (settled_at - ?2) / ?3 ORDER BY 1`, cat.ID, since, width)
		if err != nil {
			return nil, err
		}
		profit := int64(0)
		for _, step := range steps {
			profit += step.Profit
			r.Points = append(r.Points, ProfitPoint{step.T, profit})
		}
		r.Points = append(r.Points, ProfitPoint{max(now, r.Points[len(r.Points)-1].T), profit})
		race = append(race, r)
	}
	return race, nil
}

// Draw is a round the cats played, with all they staked in it.
type Draw struct {
	Period uint32 `json:"period"`
	Number int64  `json:"number"`
	At     int64  `json:"at"`
	Cats   int64  `json:"cats"`
	Staked int64  `json:"staked"`
	Won    int64  `json:"won"`
}

// Day is what a day's plays staked and won.
type Day struct {
	T      int64 `json:"t"`
	Staked int64 `json:"staked"`
	Won    int64 `json:"won"`
}

// GameStats is how the cats did in one game.
type GameStats struct {
	Game string `json:"game"`
	Period
	Best  *Play   `json:"best"`
	Edge  float64 `json:"edge"`
	Price int64   `json:"price"`
	Draws []Draw  `json:"draws"`
	Days  []Day   `json:"days"`
}

// Game sums up a game: in all, its last 20 draws, and its last 14 days.
func (s *Store) Game(ctx context.Context, game string, now int64) (g GameStats, err error) {
	g.Game = game
	err = s.db.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE payout > stake), ifnull(sum(stake), 0), ifnull(sum(payout), 0)
		FROM plays WHERE settled_at > 0 AND game = ?`, game).Scan(&g.Plays, &g.Wins, &g.Staked, &g.Won)
	if err != nil {
		return g, err
	}
	if g.Best, err = s.best(ctx, game, 0); err != nil {
		return g, err
	}
	g.Draws, err = collect(ctx, s.db, func(row row, d *Draw) error {
		return row.Scan(&d.Period, &d.Number, &d.At, &d.Cats, &d.Staked, &d.Won)
	}, `SELECT period, drawn, max(settled_at), count(DISTINCT cat_id), sum(stake), sum(payout) FROM
		(SELECT * FROM plays WHERE settled_at > 0 AND game = ? ORDER BY settled_at DESC LIMIT 2000) GROUP BY period, drawn ORDER BY 3 DESC LIMIT 20`, game)
	if err != nil {
		return g, err
	}
	today := now - now%day
	g.Days, err = collect(ctx, s.db, func(row row, d *Day) error {
		return row.Scan(&d.T, &d.Staked, &d.Won)
	}, `SELECT settled_at / 86400 * 86400, sum(stake), sum(payout) FROM plays WHERE settled_at > 0 AND settled_at >= ? AND game = ? GROUP BY 1 ORDER BY 1`,
		today-13*day, game)
	if err != nil || len(g.Days) == 0 {
		return g, err
	}
	// The days without a play count too, from the first one on.
	for t := g.Days[0].T; t <= today; t += day {
		if i, found := slices.BinarySearchFunc(g.Days, t, func(d Day, t int64) int { return cmp.Compare(d.T, t) }); !found {
			g.Days = slices.Insert(g.Days, i, Day{T: t})
		}
	}
	return g, nil
}

// SaveSession starts a session, and forgets the ones that ended.
func (s *Store) SaveSession(ctx context.Context, token []byte, address string, now, expires int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE expires_at <= ?", now); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO sessions (token, address, expires_at) VALUES (?, ?, ?)", token, address, expires)
		return err
	})
}

// Session finds whose session it is: nobody's once it ended.
func (s *Store) Session(ctx context.Context, token []byte, now int64) (address string, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT address FROM sessions WHERE token = ? AND expires_at > ?", token, now).Scan(&address)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return address, err
}

func (s *Store) EndSession(ctx context.Context, token []byte) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE token = ?", token)
	return err
}

// CountCats counts an owner's cats, and those made since a time.
func (s *Store) CountCats(ctx context.Context, owner string, since int64) (all, recent int, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT count(*) FILTER (WHERE status <> 'retired'), count(*) FILTER (WHERE created_at >= ?) FROM cats WHERE owner = ?", since, owner).
		Scan(&all, &recent)
	return all, recent, err
}

// Texts counts the texts an owner, and everyone, had read since a time.
func (s *Store) Texts(ctx context.Context, address string, since int64) (own, all int, err error) {
	return texts(ctx, s.db, address, since)
}

func texts(ctx context.Context, q querier, address string, since int64) (own, all int, err error) {
	err = q.QueryRowContext(ctx, "SELECT count(*) FILTER (WHERE address = ?), count(*) FROM texts WHERE at >= ?", address, since).Scan(&own, &all)
	return own, all, err
}

// TakeText counts one more text, unless that would pass a day's limits. It is
// taken before Claude is asked, so requests at once cannot slip past them.
func (s *Store) TakeText(ctx context.Context, address string, now int64, ownLimit, allLimit int) (ok bool, err error) {
	err = s.tx(ctx, func(tx *sql.Tx) error {
		own, all, err := texts(ctx, tx, address, now-now%day)
		if err != nil || own >= ownLimit || all >= allLimit {
			return err
		}
		ok = true
		_, err = tx.ExecContext(ctx, "INSERT INTO texts (address, at) VALUES (?, ?)", address, now)
		return err
	})
	return ok, err
}
