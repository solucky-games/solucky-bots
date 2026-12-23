// Package store keeps the farm's cats, plays and money in one SQLite file.
package store

import (
	"cmp"
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"

	_ "modernc.org/sqlite" // The database driver.

	"github.com/solucky-games/solucky-bots/internal/brain"
	"github.com/solucky-games/solucky-bots/internal/chain"
)

//go:embed schema.sql
var schema string

// ErrNotFound is a cat that does not exist.
var ErrNotFound = errors.New("there is no such cat")

// Store is the database. Its queries take turns on one connection, so a
// transaction never meets another one's half-done work.
//
// ponytail: one connection for reads too; open a second, read-only pool when
// slow reads hold up the cats.
type Store struct{ db *sql.DB }

// Open opens the database, and creates it the first time.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	return &Store{db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Ping(ctx context.Context) error {
	return s.db.QueryRowContext(ctx, "SELECT 1").Scan(new(int))
}

// tx runs a function in a transaction.
func (s *Store) tx(ctx context.Context, do func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := do(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// row is one row, of many or the only one.
type row interface{ Scan(into ...any) error }

// querier is a database or a transaction.
type querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// collect reads every row of a query.
func collect[T any](ctx context.Context, q querier, read func(row row, item *T) error, query string, args ...any) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	found := []T{} // Never null in JSON.
	for rows.Next() {
		var item T
		if err := read(rows, &item); err != nil {
			return nil, err
		}
		found = append(found, item)
	}
	return found, rows.Err()
}

// Tag is enough to draw a cat and link to it.
type Tag struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Seed uint32 `json:"seed"`
	Risk string `json:"risk"`
}

// Cat is a cat as everyone sees it. The fields without a JSON name are not public.
type Cat struct {
	Tag
	Address      string `json:"address"`
	Owner        string `json:"owner"`
	House        bool   `json:"house"`
	Status       string `json:"status"`
	RestingUntil int64  `json:"restingUntil"`
	Chips        int64  `json:"chips"`
	Put          int64  `json:"put"`
	Plays        int64  `json:"plays"`
	Wins         int64  `json:"wins"`
	Staked       int64  `json:"staked"`
	Won          int64  `json:"won"`
	Best         int64  `json:"best"`
	Copies       int64  `json:"copies"`
	Parent       *Tag   `json:"parent"`
	About        string `json:"about"`
	CreatedAt    int64  `json:"createdAt"`

	Strategy     brain.Strategy `json:"-"`
	Instructions string         `json:"-"`
	Starter      bool           `json:"-"`
	Lamports     int64          `json:"-"`
	NextGame     string         `json:"-"`
	NextAt       int64          `json:"-"`
}

const catColumns = `c.id, c.name, c.seed, c.risk, ifnull(c.address, ''), c.owner, c.house, c.status, c.resting_until, c.chips, c.put, c.plays,
	c.wins, c.staked, c.won, c.best, (SELECT count(*) FROM cats k WHERE k.parent = c.id), p.id, p.name, p.seed, p.risk, c.about, c.created_at,
	c.strategy, c.instructions, c.starter, c.lamports, c.next_game, c.next_at FROM cats c LEFT JOIN cats p ON p.id = c.parent `

func readCat(row row, c *Cat) error {
	var parent struct {
		id, seed   sql.NullInt64
		name, risk sql.NullString
	}
	var strategy []byte
	err := row.Scan(&c.ID, &c.Name, &c.Seed, &c.Risk, &c.Address, &c.Owner, &c.House, &c.Status, &c.RestingUntil, &c.Chips, &c.Put, &c.Plays,
		&c.Wins, &c.Staked, &c.Won, &c.Best, &c.Copies, &parent.id, &parent.name, &parent.seed, &parent.risk, &c.About, &c.CreatedAt,
		&strategy, &c.Instructions, &c.Starter, &c.Lamports, &c.NextGame, &c.NextAt)
	if err != nil {
		return err
	}
	if parent.id.Valid {
		c.Parent = &Tag{parent.id.Int64, parent.name.String, uint32(parent.seed.Int64), parent.risk.String}
	}
	return json.Unmarshal(strategy, &c.Strategy)
}

func (s *Store) cats(ctx context.Context, where string, args ...any) ([]Cat, error) {
	return collect(ctx, s.db, readCat, "SELECT "+catColumns+where, args...)
}

func (s *Store) Cat(ctx context.Context, id int64) (Cat, error) { return catIn(ctx, s.db, id) }

func catIn(ctx context.Context, q querier, id int64) (cat Cat, err error) {
	err = readCat(q.QueryRowContext(ctx, "SELECT "+catColumns+"WHERE c.id = ?", id), &cat)
	if errors.Is(err, sql.ErrNoRows) {
		err = ErrNotFound
	}
	return cat, err
}

// Cats lists cats, the latest to play first: an owner's, or everyone's that are not retired.
func (s *Store) Cats(ctx context.Context, owner string, limit int) ([]Cat, error) {
	where, args := "WHERE c.status <> 'retired' ", []any{}
	if owner != "" {
		where, args = "WHERE c.owner = ? ", []any{owner}
	}
	return s.cats(ctx, where+"ORDER BY (SELECT max(id) FROM plays WHERE cat_id = c.id) DESC, c.id DESC LIMIT ?", append(args, limit)...)
}

// NewCat is a cat to create.
type NewCat struct {
	Owner        string
	House        bool
	Name         string
	Seed         uint32
	Strategy     brain.Strategy
	Instructions string
	Parent       int64
	Starter      bool
	At           int64
	// Address gives the wallet of the cat with an id.
	Address func(id int64) string
	// The free starters a day: for one owner, and for everyone.
	OwnerStarters, AllStarters int
}

// ErrNoStarter is a starter asked for beyond the day's limits.
var ErrNoStarter = errors.New("no free starter is left for you today")

// Create adds a cat. The check of the day's starters is part of it, so two
// requests at once cannot both take the last one.
func (s *Store) Create(ctx context.Context, n NewCat) (cat Cat, err error) {
	strategy, err := json.Marshal(n.Strategy)
	if err != nil {
		return cat, err
	}
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if n.Starter && !n.House {
			own, all, err := starters(ctx, tx, n.Owner, n.At)
			if err != nil {
				return err
			}
			if own >= n.OwnerStarters || all >= n.AllStarters {
				return ErrNoStarter
			}
		}
		var id int64
		err := tx.QueryRowContext(ctx, `INSERT INTO cats (owner, house, name, seed, risk, about, strategy, instructions, parent, starter, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, nullif(?, 0), ?, ?) RETURNING id`,
			n.Owner, n.House, n.Name, n.Seed, n.Strategy.Risk(), n.Strategy.About(), strategy, n.Instructions, n.Parent, n.Starter, n.At).Scan(&id)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE cats SET address = ? WHERE id = ?", n.Address(id), id); err != nil {
			return err
		}
		cat, err = catIn(ctx, tx, id)
		return err
	})
	return cat, err
}

func starters(ctx context.Context, q querier, owner string, now int64) (own, all int, err error) {
	err = q.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE owner = ?), count(*) FROM cats WHERE starter AND NOT house AND created_at >= ?`,
		owner, now-now%day).Scan(&own, &all)
	return own, all, err
}

const day = 86_400

// Starters counts the free starters given today: to an owner, and to everyone.
func (s *Store) Starters(ctx context.Context, owner string, now int64) (own, all int, err error) {
	return starters(ctx, s.db, owner, now)
}

// SetStrategy gives a cat new settings, and its next play under them.
func (s *Store) SetStrategy(ctx context.Context, id int64, strategy brain.Strategy, instructions string, game chain.Kind, at int64) error {
	raw, err := json.Marshal(strategy)
	if err != nil {
		return err
	}
	_, err = s.db.ExecContext(ctx, `UPDATE cats SET strategy = ?, risk = ?, about = ?, instructions = ?, next_game = ?, next_at = ?, resting_until = 0
		WHERE id = ?`, raw, strategy.Risk(), strategy.About(), instructions, game.String(), at, id)
	return err
}

// Move changes a cat's status if it is still one of the ones named, and
// reports whether it was. Two people, or a person and the farm, can act at once.
func (s *Store) Move(ctx context.Context, id int64, to string, from ...string) (bool, error) {
	froms, err := json.Marshal(from)
	if err != nil {
		return false, err
	}
	result, err := s.db.ExecContext(ctx, "UPDATE cats SET status = ? WHERE id = ? AND status IN (SELECT value FROM json_each(?))", to, id, froms)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

// Schedule sets when a cat plays next.
func (s *Store) Schedule(ctx context.Context, id int64, game chain.Kind, at int64) error {
	_, err := s.db.ExecContext(ctx, "UPDATE cats SET next_game = ?, next_at = ? WHERE id = ?", game.String(), at, id)
	return err
}

// Rest sends a cat to sleep until a time, when it plays its next game.
func (s *Store) Rest(ctx context.Context, id, until int64, game chain.Kind, at int64) error {
	_, err := s.db.ExecContext(ctx, "UPDATE cats SET resting_until = ?, next_game = ?, next_at = ? WHERE id = ?", until, game.String(), at, id)
	return err
}

// SetLamports notes what is in a cat's wallet.
func (s *Store) SetLamports(ctx context.Context, id, lamports int64) error {
	_, err := s.db.ExecContext(ctx, "UPDATE cats SET lamports = ? WHERE id = ?", lamports, id)
	return err
}

// Due lists the cats whose next play is now, the longest waiting first.
func (s *Store) Due(ctx context.Context, now int64, limit int) ([]Cat, error) {
	return s.cats(ctx, "WHERE c.status = 'playing' AND c.next_at <= ? ORDER BY c.next_at LIMIT ?", now, limit)
}

// CatsIn lists cats by status, from an id on.
func (s *Store) CatsIn(ctx context.Context, after int64, limit int, statuses ...string) ([]Cat, error) {
	list, err := json.Marshal(statuses)
	if err != nil {
		return nil, err
	}
	return s.cats(ctx, "WHERE c.id > ? AND c.status IN (SELECT value FROM json_each(?)) ORDER BY c.id LIMIT ?", after, list, limit)
}

// Waiting lists the cats the farm still has to move money for: a starter to
// give, or a retirement to finish. A broke owner's cat, or one without a
// starter, waits for SOL sent to it, which deposits finds.
func (s *Store) Waiting(ctx context.Context, limit int) ([]Cat, error) {
	return s.cats(ctx, `WHERE c.status = 'retiring' OR c.starter AND (c.status = 'new' OR c.house AND c.status = 'broke')
		ORDER BY c.id LIMIT ?`, limit)
}

// HouseCats lists the farm's own cats that are not retired.
func (s *Store) HouseCats(ctx context.Context) ([]Cat, error) {
	return s.cats(ctx, "WHERE c.house AND c.status <> 'retired' ORDER BY c.id")
}

// Play is one bet, ticket or guess.
type Play struct {
	ID        int64  `json:"id"`
	Cat       Tag    `json:"cat"`
	Game      string `json:"game"`
	Period    uint32 `json:"period"`
	Bet       string `json:"bet"`
	Numbers   []int  `json:"numbers"`
	Stake     int64  `json:"stake"`
	Status    string `json:"status"`
	Payout    int64  `json:"payout"`
	Drawn     int64  `json:"drawn"`
	At        int64  `json:"at"`
	SettledAt int64  `json:"settledAt"`
	Signature string `json:"signature"`

	Edge      float64 `json:"-"`
	LastValid uint64  `json:"-"`
	// Address is its cat's wallet.
	Address string `json:"-"`
}

const playColumns = `p.id, c.id, c.name, c.seed, c.risk, p.game, p.period, p.bet, p.numbers, p.stake, p.status, p.payout, p.drawn, p.at, p.settled_at,
	p.signature, p.edge, p.last_valid, c.address FROM plays p JOIN cats c ON c.id = p.cat_id `

func readPlay(row row, p *Play) error {
	var numbers []byte
	err := row.Scan(&p.ID, &p.Cat.ID, &p.Cat.Name, &p.Cat.Seed, &p.Cat.Risk, &p.Game, &p.Period, &p.Bet, &numbers, &p.Stake, &p.Status, &p.Payout,
		&p.Drawn, &p.At, &p.SettledAt, &p.Signature, &p.Edge, &p.LastValid, &p.Address)
	if err != nil {
		return err
	}
	return json.Unmarshal(numbers, &p.Numbers)
}

func (s *Store) plays(ctx context.Context, where string, args ...any) ([]Play, error) {
	return collect(ctx, s.db, readPlay, "SELECT "+playColumns+where, args...)
}

// Plays lists plays, the newest first. Zero values leave a filter out.
func (s *Store) Plays(ctx context.Context, cat int64, game string, before int64, limit int) ([]Play, error) {
	where, args := "WHERE true", []any{}
	if cat != 0 {
		where, args = where+" AND p.cat_id = ?", append(args, cat)
	}
	if game != "" {
		where, args = where+" AND p.game = ?", append(args, game)
	}
	if before != 0 {
		where, args = where+" AND p.id < ?", append(args, before)
	}
	return s.plays(ctx, where+" ORDER BY p.id DESC LIMIT ?", append(args, limit)...)
}

// Sending lists the plays nobody knows the end of: after a restart, their
// signatures tell whether they landed.
func (s *Store) Sending(ctx context.Context) ([]Play, error) {
	return s.plays(ctx, "WHERE p.settled_at = 0 AND p.status = 'sending' ORDER BY p.id")
}

// OpenIn lists the plays that wait for a round's result.
func (s *Store) OpenIn(ctx context.Context, game chain.Kind, period uint32) ([]Play, error) {
	return s.plays(ctx, "WHERE p.settled_at = 0 AND p.status = 'open' AND p.game = ? AND p.period = ? ORDER BY p.id", game.String(), period)
}

// Unsettled counts a cat's plays that are not over, and its transfers on their way.
func (s *Store) Unsettled(ctx context.Context, cat int64) (n int, err error) {
	err = s.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM plays WHERE cat_id = ?1 AND settled_at = 0 AND status <> 'failed')
		+ (SELECT count(*) FROM transfers WHERE cat_id = ?1 AND status = 'sending')`, cat).Scan(&n)
	return n, err
}

// ErrStopped is a play for a cat that was paused or retired meanwhile.
var ErrStopped = errors.New("the cat stopped playing")

// Start saves a signed play before it is sent, with its cat's next one: after
// a crash, the signature tells whether it landed. A cat that no longer plays
// gets none, so a cat that retires has no bet on its way once it is retiring.
func (s *Store) Start(ctx context.Context, p Play, game chain.Kind, next int64) (Play, error) {
	numbers, err := json.Marshal(p.Numbers)
	if err != nil {
		return p, err
	}
	p.Status, p.Drawn = "sending", -1
	err = s.tx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, "UPDATE cats SET next_game = ?, next_at = ?, resting_until = 0 WHERE id = ? AND status = 'playing'",
			game.String(), next, p.Cat.ID)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n == 0 {
			return cmp.Or(err, ErrStopped)
		}
		return tx.QueryRowContext(ctx, `INSERT INTO plays (cat_id, game, period, bet, numbers, stake, edge, status, at, signature, last_valid)
			VALUES (?, ?, ?, ?, ?, ?, ?, 'sending', ?, ?, ?) RETURNING id`,
			p.Cat.ID, p.Game, p.Period, p.Bet, numbers, p.Stake, p.Edge, p.At, p.Signature, p.LastValid).Scan(&p.ID)
	})
	return p, err
}

// Landed marks a play as on-chain, and its round as one to settle.
func (s *Store) Landed(ctx context.Context, p Play) (Play, error) {
	p.Status = "open"
	return p, s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE plays SET status = 'open' WHERE id = ? AND status = 'sending'", p.ID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO rounds (game, period, status) VALUES (?, ?, 'open') ON CONFLICT DO UPDATE SET status = 'open'", p.Game, p.Period)
		return err
	})
}

// Fail marks a play that never took its stake.
func (s *Store) Fail(ctx context.Context, p Play) (Play, error) {
	p.Status = "failed"
	_, err := s.db.ExecContext(ctx, "UPDATE plays SET status = 'failed' WHERE id = ? AND status = 'sending'", p.ID)
	return p, err
}

// Settle records a play's result, once: in its play and in its cat's totals.
func (s *Store) Settle(ctx context.Context, p Play, payout, drawn, at int64) (play Play, cat Cat, err error) {
	p.Status, p.Payout, p.Drawn, p.SettledAt = "lost", payout, drawn, at
	won := 0
	if payout > p.Stake { // A win comes out ahead: alone in a lottery draw, a cat gets back only part of its ticket.
		p.Status, won = "won", 1
	}
	err = s.tx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, "UPDATE plays SET status = ?, payout = ?, drawn = ?, settled_at = ? WHERE id = ? AND status = 'open'",
			p.Status, payout, drawn, at, p.ID)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return cmp.Or(err, fmt.Errorf("play %d was not open", p.ID))
		}
		_, err = tx.ExecContext(ctx, `UPDATE cats SET plays = plays + 1, wins = wins + ?, staked = staked + ?, won = won + ?, best = max(best, ?),
			chips = chips - ? + ? WHERE id = ?`, won, p.Stake, payout, int64(won)*payout, p.Stake, payout, p.Cat.ID)
		if err != nil {
			return err
		}
		cat, err = catIn(ctx, tx, p.Cat.ID)
		return err
	})
	return p, cat, err
}

// Streak is how many of a cat's last roulette bets it lost, or won, in a row.
func (s *Store) Streak(ctx context.Context, cat int64) (losses, wins int, err error) {
	results, err := collect(ctx, s.db, func(row row, won *bool) error { return row.Scan(won) },
		"SELECT status = 'won' FROM plays WHERE cat_id = ? AND game = 'roulette' AND settled_at > 0 ORDER BY settled_at DESC, id DESC LIMIT 12", cat)
	for _, won := range results {
		if won != results[0] {
			break
		}
		if won {
			wins++
		} else {
			losses++
		}
	}
	return losses, wins, err
}

// Result is what a cat won or lost since a time.
func (s *Store) Result(ctx context.Context, cat, since int64) (chips int64, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT ifnull(sum(payout - stake), 0) FROM plays WHERE cat_id = ? AND settled_at >= ?", cat, since).Scan(&chips)
	return chips, err
}

// Round is a round the cats played.
type Round struct {
	Game   chain.Kind
	Period uint32
	Drawn  int64
}

func readRound(row row, r *Round) error {
	var game string
	err := row.Scan(&game, &r.Period, &r.Drawn)
	r.Game, _ = chain.ParseKind(game)
	return err
}

// OpenRounds lists the rounds the farm still has to draw or pay.
func (s *Store) OpenRounds(ctx context.Context) ([]Round, error) {
	return collect(ctx, s.db, readRound, "SELECT game, period, drawn FROM rounds WHERE status = 'open' ORDER BY period")
}

// SettledSpins lists the settled roulette rounds that ended before a minute.
func (s *Store) SettledSpins(ctx context.Context, before uint32, limit int) ([]Round, error) {
	return collect(ctx, s.db, readRound, `SELECT game, period, drawn FROM rounds WHERE status = 'settled' AND game = 'roulette' AND period < ?
		ORDER BY period LIMIT ?`, before, limit)
}

// SetRound notes a round's status and the number it drew.
func (s *Store) SetRound(ctx context.Context, r Round, status string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE rounds SET status = ?, drawn = ? WHERE game = ? AND period = ?", status, r.Drawn, r.Game.String(), r.Period)
	return err
}

// Drawn counts how often each roulette number came up in the last rounds the cats played.
func (s *Store) Drawn(ctx context.Context) (counts [100]int, err error) {
	numbers, err := collect(ctx, s.db, func(row row, n *int) error { return row.Scan(n) },
		"SELECT drawn FROM rounds WHERE game = 'roulette' AND drawn BETWEEN 0 AND 99 ORDER BY period DESC LIMIT 300")
	for _, n := range numbers {
		counts[n]++
	}
	return counts, err
}

// Transfer is chips that came into a cat or left it other than by playing.
type Transfer struct {
	ID, CatID       int64
	Kind            string
	Chips, Lamports int64
	Signature       string
	LastValid       uint64
	At              int64
}

// StartTransfer saves a signed transfer before it is sent.
func (s *Store) StartTransfer(ctx context.Context, t Transfer) (Transfer, error) {
	err := s.db.QueryRowContext(ctx, `INSERT INTO transfers (cat_id, kind, chips, lamports, status, signature, last_valid, at)
		VALUES (?, ?, ?, ?, 'sending', ?, ?, ?) RETURNING id`, t.CatID, t.Kind, t.Chips, t.Lamports, t.Signature, t.LastValid, t.At).Scan(&t.ID)
	return t, err
}

// FinishTransfer records whether a transfer landed, once. Chips that landed
// join the cat's, and wake it up if it had none.
func (s *Store) FinishTransfer(ctx context.Context, t Transfer, landed bool) (cat Cat, err error) {
	status := "failed"
	if landed {
		status = "done"
	}
	err = s.tx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, "UPDATE transfers SET status = ? WHERE id = ? AND status = 'sending'", status, t.ID)
		if err != nil {
			return err
		}
		if n, err := result.RowsAffected(); err != nil || n != 1 {
			return cmp.Or(err, fmt.Errorf("transfer %d was not on its way", t.ID))
		}
		if landed {
			_, err := tx.ExecContext(ctx, `UPDATE cats SET chips = chips + ?1, put = put + max(?1, 0),
				status = CASE WHEN ?1 > 0 AND status IN ('new', 'broke') THEN 'playing' ELSE status END WHERE id = ?2`, t.Chips, t.CatID)
			if err != nil {
				return err
			}
		}
		cat, err = catIn(ctx, tx, t.CatID)
		return err
	})
	return cat, err
}

// PendingTransfers lists the transfers nobody knows the end of.
func (s *Store) PendingTransfers(ctx context.Context) ([]Transfer, error) {
	return collect(ctx, s.db, func(row row, t *Transfer) error {
		return row.Scan(&t.ID, &t.CatID, &t.Kind, &t.Chips, &t.Lamports, &t.Signature, &t.LastValid, &t.At)
	}, "SELECT id, cat_id, kind, chips, lamports, signature, last_valid, at FROM transfers WHERE status = 'sending' ORDER BY id")
}

// Lent is the SOL the farm gave a cat for its starters, and when it last did.
// One still on its way counts: if it lands, sending another would pay twice.
func (s *Store) Lent(ctx context.Context, cat int64) (lamports, last int64, err error) {
	err = s.db.QueryRowContext(ctx, "SELECT ifnull(sum(lamports), 0), ifnull(max(at), 0) FROM transfers WHERE cat_id = ? AND kind = 'starter' AND status <> 'failed'", cat).
		Scan(&lamports, &last)
	return lamports, last, err
}

// Fix sets a cat's chips to what the chain says, and keeps a trace of it.
func (s *Store) Fix(ctx context.Context, cat Cat, chips, now int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO transfers (cat_id, kind, chips, lamports, status, signature, last_valid, at)
			VALUES (?, 'fix', ?, 0, 'done', '', 0, ?)`, cat.ID, chips-cat.Chips, now)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE cats SET chips = ? WHERE id = ?", chips, cat.ID)
		return err
	})
}
