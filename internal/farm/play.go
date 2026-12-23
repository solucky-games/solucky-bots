package farm

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/gagliardetto/solana-go"

	"github.com/solucky-games/solucky-bots/internal/brain"
	"github.com/solucky-games/solucky-bots/internal/chain"
	"github.com/solucky-games/solucky-bots/internal/store"
)

const (
	// tooLate is how many seconds before a round ends the cats stop betting on
	// it: a later bet could land in the next round, which refuses it.
	tooLate = 13
	// perTurn is how many cats bet at once: 3 a second, which the public RPC takes.
	perTurn = 6
)

// play places the bets of the cats whose time has come.
func (f *Farm) play(ctx context.Context) error {
	if f.Halted() != "" || f.Now()%60 >= 60-tooLate {
		return nil
	}
	cats, err := f.store.Due(ctx, f.Now(), perTurn)
	if err != nil || len(cats) == 0 {
		return err
	}
	purses := make([]solana.PublicKey, len(cats))
	for i, cat := range cats {
		purses[i] = f.chain.Purse(f.catKey(cat.ID).PublicKey())
	}
	accounts, err := f.chain.Accounts(ctx, purses...)
	if err != nil {
		return err
	}
	drawn, err := f.store.Drawn(ctx)
	if err != nil {
		return err
	}
	var problems []error
	for i, cat := range cats {
		chips, err := f.chips(accounts[i])
		if err == nil {
			err = f.bet(ctx, cat, chips, drawn)
		}
		if err != nil { // The others still play.
			problems = append(problems, fmt.Errorf("cat %d: %w", cat.ID, err))
		}
	}
	return errors.Join(problems...)
}

// chips is what is in a purse. A cat that never had chips has no purse.
func (f *Farm) chips(account *chain.Account) (int64, error) {
	if account == nil {
		return 0, nil
	}
	purse, err := chain.DecodePurse(account.Data)
	if err != nil {
		f.halt(mismatch, true)
	}
	return int64(purse.Total()), err
}

// bet places one cat's next play, if it can, and plans the one after.
func (f *Farm) bet(ctx context.Context, cat store.Cat, chips int64, drawn [100]int) error {
	now := f.Now()
	game, _ := chain.ParseKind(cat.NextGame)
	length := cmp.Or(game.Seconds(), day) // One guess a day, though its round goes on.
	next, at := cat.Strategy.Next(cat.ID, now)
	for next == game && at/length == now/length { // One play a round.
		next, at = cat.Strategy.Next(cat.ID, at)
	}
	if now/length != cat.NextAt/length || now%length >= length-tooLate {
		// Its round went by while the farm was stopped or busy.
		return f.store.Schedule(ctx, cat.ID, next, at)
	}

	play, instruction, err := f.choose(ctx, cat, game, chips, now, drawn)
	if err != nil {
		return err
	}
	if instruction == nil {
		if broke, err := f.broke(ctx, &cat, chips); err != nil {
			return err
		} else if broke {
			f.Live.Cat(cat)
		}
		return f.store.Schedule(ctx, cat.ID, next, at)
	}
	tx, err := f.chain.Sign(ctx, []solana.PrivateKey{f.wallet, f.catKey(cat.ID)}, instruction)
	if err != nil {
		return err
	}
	play.Signature, play.LastValid = tx.Signature, tx.LastValid
	if play, err = f.store.Start(ctx, play, next, at); errors.Is(err, store.ErrStopped) {
		return nil // Its owner paused or retired it just now. Nothing was sent.
	} else if err != nil {
		// Nothing was sent. Trying the same again would only fail the same way.
		return cmp.Or(f.store.Schedule(ctx, cat.ID, next, at), err)
	}
	f.Live.Play(play)
	f.tasks.Go(func() { f.land(ctx, play, tx) })
	return nil
}

// choose decides what a cat bets, and builds the instruction. There is none
// when the cat, or the bank, cannot afford it.
func (f *Farm) choose(ctx context.Context, cat store.Cat, game chain.Kind, chips, now int64, drawn [100]int) (p store.Play, _ solana.Instruction, err error) {
	c, owner := f.look(), f.catKey(cat.ID).PublicKey()
	p = store.Play{Cat: cat.Tag, Game: game.String(), At: now, Numbers: []int{}}

	if game == chain.Roulette {
		losses, wins, err := f.store.Streak(ctx, cat.ID)
		if err != nil {
			return p, nil, err
		}
		wager := cat.Strategy.Wager(chips, losses, wins, drawn, f.rng)
		// The bank must be able to pay every open bet. What it cannot cover is halved.
		room := int64(c.bank.Chips) - int64(c.bank.Held)
		for wager.Chips >= brain.MinBet && win(wager.Chips, len(wager.Numbers), c.games[game].FeeBps) > room {
			wager.Chips /= 2
		}
		if wager.Chips < brain.MinBet {
			return p, nil, nil
		}
		p.Period, p.Bet, p.Numbers, p.Stake = uint32(now/60), wager.Words, wager.Numbers, wager.Chips
		// Wins are rounded down, so small bets on many numbers lose more than the 2%.
		p.Edge = float64(p.Stake) - float64(int64(len(p.Numbers))*win(p.Stake, len(p.Numbers), c.games[game].FeeBps))/100
		return p, f.chain.PlaceBets(owner, p.Period, chain.Stake{Numbers: p.Numbers, Chips: uint64(p.Stake)}), nil
	}

	price, count, word := int64(c.games[game].TicketPrice), int64(1), "ticket"
	switch game {
	case chain.Hourly:
		p.Period = uint32(now / 3_600)
	case chain.Daily:
		p.Period, count = uint32(now/day), int64(cat.Strategy.DailyTickets)
	case chain.Guess:
		p.Period, word = c.games[game].CurrentRound, "guess"
	}
	count = min(count, chips/price)
	if count < 1 {
		return p, nil, nil
	}
	round, picked, keys := f.chain.Round(game, p.Period), []uint32{}, []solana.PublicKey{}
	for int64(len(picked)) < count {
		if n := uint32(f.rng.Int64N(int64(c.config.MaxNumber) + 1)); !slices.Contains(picked, n) {
			picked, keys = append(picked, n), append(keys, f.chain.Ticket(round, n))
		}
	}
	// The program skips a number someone holds, and does not charge for it. Those
	// are left out, so the stake is what the chain takes. One taken in the moment
	// before this lands still slips through, and reconcile mends the books.
	held, err := f.chain.Accounts(ctx, keys...)
	if err != nil {
		return p, nil, err
	}
	tickets := []uint32{}
	for i, n := range picked {
		if held[i] == nil {
			tickets, p.Numbers = append(tickets, n), append(p.Numbers, int(n))
		}
	}
	if count = int64(len(tickets)); count < 1 {
		return p, nil, nil
	}
	p.Bet, p.Stake = fmt.Sprintf("%d tickets", count), count*price
	if count == 1 {
		p.Bet = word + " " + thousands(p.Numbers[0])
	}
	p.Edge = float64(p.Stake) * float64(c.games[game].FeeBps) / 10_000
	if game == chain.Guess { // 1 chance in 21 million: what it costs is what it loses.
		p.Edge = float64(p.Stake)
	}
	return p, f.chain.BuyTickets(owner, game, p.Period, tickets, uint64(price)), nil
}

// win is what a roulette bet pays when one of its numbers comes up, as the program counts it.
func win(stake int64, numbers int, feeBps uint16) int64 {
	return stake * 100 * (10_000 - int64(feeBps)) / (int64(numbers) * 10_000)
}

func thousands(n int) string {
	if n < 1_000 {
		return fmt.Sprint(n)
	}
	return fmt.Sprintf("%s,%03d", thousands(n/1_000), n%1_000)
}

// land waits for a play to be confirmed, and notes how that went.
func (f *Farm) land(ctx context.Context, play store.Play, tx chain.Tx) {
	err := f.chain.Land(ctx, tx)
	switch {
	case err == nil:
		play, err = f.store.Landed(ctx, play)
	case f.refused(err):
		f.log.Warn("a play was refused", "play", play.ID, "game", play.Game, "stake", play.Stake, "err", err)
		play, err = f.store.Fail(ctx, play)
	}
	if err != nil {
		// Mostly because the farm is stopping: the next start looks it up.
		f.log.Warn("a play is on its way", "play", play.ID, "err", err)
		return
	}
	f.Live.Play(play)
}

// broke sends a cat to sleep when it cannot pay for any of its games, and
// waits for no result that could change that.
func (f *Farm) broke(ctx context.Context, cat *store.Cat, chips int64) (bool, error) {
	least := int64(brain.TicketPrice)
	if cat.Strategy.EveryMinutes > 0 {
		least = brain.MinBet
	}
	if chips >= least || cat.Status != "playing" {
		return false, nil
	}
	if waiting, err := f.store.Unsettled(ctx, cat.ID); err != nil || waiting > 0 {
		return false, err
	}
	moved, err := f.store.Move(ctx, cat.ID, "broke", "playing")
	if moved {
		cat.Status = "broke"
	}
	return moved, err
}

// recoverPlays finds out what happened to the plays that were on their way
// when the farm last stopped.
func (f *Farm) recoverPlays(ctx context.Context) {
	plays, err := f.store.Sending(ctx)
	if err != nil {
		f.log.Error("recover plays", "err", err)
	}
	for _, p := range plays {
		f.tasks.Go(func() { f.land(ctx, p, chain.Tx{Signature: p.Signature, LastValid: p.LastValid}) })
	}
}
