package farm

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/gagliardetto/solana-go"

	"github.com/solucky-games/solucky-bots/internal/chain"
	"github.com/solucky-games/solucky-bots/internal/store"
)

const (
	// late is how long after its end a round can stay unpaid before betting
	// stops: every open bet borrows from the casino's cashier.
	late = 5 * 60
	// logged is how long after its end a round's payments must be in the logs.
	logged = 3 * 60
	// A closed round is drawn with the hash of one slot, which the cluster
	// remembers for 512 slots. After that it has to be closed again.
	drawable = 500
)

// settle moves every finished round the cats played one step on: close it,
// draw it, then pay it. Anyone may do the same at the same time, so each turn
// starts from what the chain says.
func (f *Farm) settle(ctx context.Context) error {
	open, err := f.store.OpenRounds(ctx)
	if err != nil {
		return err
	}
	now, behindNow := f.Now(), false
	rounds, keys := []store.Round{}, []solana.PublicKey{chain.Clock}
	for _, r := range open {
		end := (int64(r.Period) + 1) * r.Game.Seconds() // 0 for Guess: its rounds can be drawn at any time.
		if end > now {
			continue
		}
		behindNow = behindNow || r.Game != chain.Guess && now-end > late
		rounds, keys = append(rounds, r), append(keys, f.chain.Round(r.Game, r.Period))
	}
	f.halt(behind, behindNow)
	if len(rounds) == 0 {
		return nil
	}
	accounts, err := f.chain.Accounts(ctx, keys...)
	if err != nil {
		return err
	}
	if accounts[0] == nil {
		return errors.New("the cluster has no clock")
	}
	slot, unix, err := chain.DecodeClock(accounts[0].Data)
	if err != nil {
		return err
	}
	var steps sync.WaitGroup
	for i, r := range rounds {
		steps.Go(func() {
			if err := f.step(ctx, r, keys[i+1], accounts[i+1], slot, unix); err != nil && ctx.Err() == nil {
				// Often another wallet took the same step first. The next turn sees it.
				f.log.Warn("settle a round", "game", r.Game.String(), "period", r.Period, "err", err)
			}
		})
	}
	steps.Wait()
	return nil
}

// step moves one round on.
func (f *Farm) step(ctx context.Context, r store.Round, address solana.PublicKey, account *chain.Account, slot uint64, unix int64) error {
	if account == nil {
		return f.pruned(ctx, r, address)
	}
	round, err := chain.DecodeRound(account.Data)
	if err != nil {
		f.halt(mismatch, true)
		return err
	}
	switch round.Status {
	case chain.Open:
		if unix < (int64(r.Period)+1)*r.Game.Seconds() {
			return nil // The cluster's clock runs a second or so behind ours, and the program goes by its own.
		}
		if r.Game == chain.Guess {
			if done, err := f.missed(ctx, r, address, round); done || err != nil {
				return err
			}
		}
		f.Live.round(r, "spinning")
		return f.send(ctx, f.chain.CloseRound(address))
	case chain.Closed:
		if slot <= round.TargetSlot {
			return nil
		}
		if slot > round.TargetSlot+drawable {
			return f.send(ctx, f.chain.CloseRound(address))
		}
		return f.send(ctx, f.chain.DrawRound(r.Game, address))
	}
	if r.Game == chain.Roulette {
		return f.payBets(ctx, r, address, int64(round.WinningNumber))
	}
	return f.payTickets(ctx, r, address, round)
}

// payBets pays the winners of a drawn roulette round and closes its other
// bets, strangers' too: until the last winner is paid, the bank keeps their
// chips aside, and until the last bet is closed the cashier misses its SOL.
func (f *Farm) payBets(ctx context.Context, r store.Round, round solana.PublicKey, number int64) error {
	plays, err := f.store.OpenIn(ctx, r.Game, r.Period)
	if err != nil {
		return err
	}
	if r.Drawn < 0 {
		r.Drawn = number
		if err := f.store.SetRound(ctx, r, "open"); err != nil {
			return err
		}
		f.Live.round(r, "drawn")
	}
	winners := []store.Play{}
	for _, p := range plays {
		if slices.Contains(p.Numbers, int(number)) {
			winners = append(winners, p)
		} else if err := f.result(ctx, p, 0, number); err != nil {
			return err
		}
	}

	bets, err := f.chain.Bets(ctx, round)
	if err != nil {
		return err
	}
	var closes, claims []solana.Instruction
	for _, bet := range bets {
		if bet.Wins[number] > 0 {
			claims = append(claims, f.chain.ClaimBet(round, bet.Owner))
		} else {
			closes = append(closes, f.chain.CloseBet(round, bet.Owner))
		}
	}
	if len(bets) > 0 {
		// As many as fit in a transaction. The next turn finds what is left.
		for part := range slices.Chunk(closes, 20) {
			err = errors.Join(err, f.send(ctx, part...))
		}
		for part := range slices.Chunk(claims, 8) {
			err = errors.Join(err, f.send(ctx, part...))
		}
		return err
	}
	for _, p := range winners {
		payout, err := f.payout(ctx, round, p)
		if err != nil {
			return err
		}
		if err := f.result(ctx, p, payout, number); err != nil {
			return err
		}
	}
	return f.store.SetRound(ctx, r, "settled")
}

// payout finds what a winning bet was paid in the logs of its claim, whoever
// sent it: only they include its share of a jackpot.
func (f *Farm) payout(ctx context.Context, round solana.PublicKey, p store.Play) (int64, error) {
	prize, err := f.claimed(ctx, round, p)
	if err != nil || prize.Payout > 0 {
		return int64(prize.Payout), err
	}
	if f.Now() < (int64(p.Period)+1)*60+logged {
		return 0, fmt.Errorf("play %d won, but its payment is not in the logs yet", p.ID)
	}
	// The logs are gone. The bet's own win is right unless it hit a jackpot,
	// and then the next check of its chips finds the rest.
	f.log.Error("a payment is missing from the logs", "play", p.ID)
	return win(p.Stake, len(p.Numbers), f.look().games[chain.Roulette].FeeBps), nil
}

// claimed finds the prize a roulette bet was paid in its logs, if it was.
func (f *Farm) claimed(ctx context.Context, round solana.PublicKey, p store.Play) (chain.Prize, error) {
	cat, err := solana.PublicKeyFromBase58(p.Address)
	if err != nil {
		return chain.Prize{}, err
	}
	logs, err := f.chain.Logs(ctx, f.chain.Bet(round, cat), 10)
	if err != nil {
		return chain.Prize{}, err
	}
	for _, lines := range logs {
		for _, prize := range f.chain.Prizes(lines) {
			if prize.Kind == chain.Roulette && prize.Period == p.Period && prize.Winner == cat {
				return prize, nil
			}
		}
	}
	return chain.Prize{}, nil
}

// payTickets pays the winner of a drawn lottery or Guess round, then notes the
// cats' results and gives their tickets' SOL back to the cashier.
func (f *Farm) payTickets(ctx context.Context, r store.Round, address solana.PublicKey, round chain.Round) error {
	if round.Status == chain.Drawn {
		var ticket chain.Ticket
		var err error
		if r.Game == chain.Guess {
			ticket, err = f.chain.TicketAt(ctx, address, round.WinningIndex)
		} else {
			var accounts []*chain.Account
			accounts, err = f.chain.Accounts(ctx, f.chain.Ticket(address, round.WinningNumber))
			if err == nil && accounts[0] == nil {
				err = errors.New("the winning ticket is missing")
			}
			if err == nil {
				ticket, err = chain.DecodeTicket(accounts[0].Data)
			}
		}
		if err != nil {
			return err
		}
		return f.send(ctx, f.chain.ClaimPrize(address, ticket.Number, ticket.Owner))
	}

	plays, err := f.store.OpenIn(ctx, r.Game, r.Period)
	if err != nil {
		return err
	}
	var numbers []uint32
	var keys []solana.PublicKey
	for _, p := range plays {
		for _, n := range p.Numbers {
			numbers, keys = append(numbers, uint32(n)), append(keys, f.chain.Ticket(address, uint32(n)))
		}
	}
	tickets, err := f.chain.Accounts(ctx, keys...)
	if err != nil {
		return err
	}
	var closes []solana.Instruction
	for i, ticket := range tickets {
		if ticket != nil {
			closes = append(closes, f.chain.CloseTicket(address, numbers[i]))
		}
	}
	for part := range slices.Chunk(closes, 20) {
		// The SOL is the casino's. Failing to return it must not hold up the results.
		_ = f.send(ctx, part...)
	}

	r.Drawn = int64(round.DrawnNumber)
	if r.Game == chain.Guess {
		r.Drawn = int64(round.WinningNumber)
	}
	f.Live.round(r, "drawn")
	for _, p := range plays {
		payout := int64(0)
		if slices.Contains(p.Numbers, int(round.WinningNumber)) && round.Winner.String() == p.Address {
			payout = int64(round.Payout)
		}
		if err := f.result(ctx, p, payout, r.Drawn); err != nil {
			return err
		}
	}
	return f.store.SetRound(ctx, r, "settled")
}

// missed notes the guesses that a draw has already checked, and reports
// whether that was all of them. A Guess round goes on until someone wins it.
func (f *Farm) missed(ctx context.Context, r store.Round, address solana.PublicKey, round chain.Round) (bool, error) {
	plays, err := f.store.OpenIn(ctx, r.Game, r.Period)
	if err != nil {
		return false, err
	}
	keys := make([]solana.PublicKey, len(plays))
	for i, p := range plays {
		keys[i] = f.chain.Ticket(address, uint32(p.Numbers[0]))
	}
	tickets, err := f.chain.Accounts(ctx, keys...)
	if err != nil {
		return false, err
	}
	waiting := 0
	for i, p := range plays {
		if tickets[i] == nil {
			return false, fmt.Errorf("the ticket of play %d is missing", p.ID)
		}
		ticket, err := chain.DecodeTicket(tickets[i].Data)
		if err != nil {
			return false, err
		}
		if ticket.Index >= round.Checked {
			waiting++
		} else if err := f.result(ctx, p, 0, -1); err != nil {
			return false, err
		}
	}
	if waiting > 0 {
		return false, nil
	}
	return true, f.store.SetRound(ctx, r, "settled")
}

// pruned settles the cats' plays in a roulette round that is gone. The
// program prunes a round only once it has paid every winner, an hour after its
// end: a winning bet's claim is in that bet's own logs, and a bet without one lost.
func (f *Farm) pruned(ctx context.Context, r store.Round, address solana.PublicKey) error {
	if r.Game != chain.Roulette || f.Now() < (int64(r.Period)+1)*60+3_600 {
		return errors.New("the round is missing") // The RPC is behind.
	}
	plays, err := f.store.OpenIn(ctx, r.Game, r.Period)
	if err != nil {
		return err
	}
	prizes := make([]chain.Prize, len(plays))
	for i, p := range plays {
		if prizes[i], err = f.claimed(ctx, address, p); err != nil {
			return err
		}
		if prizes[i].Payout > 0 {
			r.Drawn = int64(prizes[i].Number)
		}
	}
	if r.Drawn < 0 {
		f.log.Warn("a round is gone, and no cat won it: which number it drew is not known", "period", r.Period)
	}
	for i, p := range plays {
		if err := f.result(ctx, p, int64(prizes[i].Payout), r.Drawn); err != nil {
			return err
		}
	}
	return f.store.SetRound(ctx, r, "settled")
}

// result records how a play ended, and sends its cat to rest or to sleep if
// that was its limit.
func (f *Farm) result(ctx context.Context, p store.Play, payout, drawn int64) error {
	now := f.Now()
	p, cat, err := f.store.Settle(ctx, p, payout, drawn, now)
	if err != nil {
		return err
	}
	f.Live.Play(p)
	defer func() { f.Live.Cat(cat) }()
	if broke, err := f.broke(ctx, &cat, cat.Chips); broke || err != nil {
		return err
	}
	stop, take := int64(cat.Strategy.StopLoss), int64(cat.Strategy.TakeProfit)
	if cat.Status != "playing" || cat.RestingUntil > now || stop == 0 && take == 0 {
		return nil
	}
	midnight := now - now%day
	won, err := f.store.Result(ctx, cat.ID, midnight)
	if err != nil {
		return err
	}
	first := cat.Chips - won // What it began the day with, top-ups included.
	if stop > 0 && won*100 <= -first*stop || take > 0 && won*100 >= first*take {
		game, at := cat.Strategy.Next(cat.ID, midnight+day)
		cat.RestingUntil = midnight + day
		return f.store.Rest(ctx, cat.ID, cat.RestingUntil, game, at)
	}
	return nil
}

// prune removes the roulette rounds that ended over an hour ago: their SOL
// goes back to the casino's cashier.
func (f *Farm) prune(ctx context.Context) error {
	spins, err := f.store.SettledSpins(ctx, uint32(f.Now()/60-61), 100)
	if err != nil || len(spins) == 0 {
		return err
	}
	keys := make([]solana.PublicKey, len(spins))
	for i, r := range spins {
		keys[i] = f.chain.Round(r.Game, r.Period)
	}
	accounts, err := f.chain.Accounts(ctx, keys...)
	if err != nil {
		return err
	}
	var prunes []solana.Instruction
	var kept []store.Round
	for i, r := range spins {
		if accounts[i] == nil { // Another wallet did it.
			if err := f.store.SetRound(ctx, r, "pruned"); err != nil {
				return err
			}
			continue
		}
		round, err := chain.DecodeRound(accounts[i].Data)
		if err != nil {
			return err
		}
		if round.Status != chain.Settled { // A winner turned up that is not paid yet.
			if err := f.store.SetRound(ctx, r, "open"); err != nil {
				return err
			}
			continue
		}
		prunes, kept = append(prunes, f.chain.PruneRound(keys[i])), append(kept, r)
	}
	const most = 20 // in a transaction
	for i := 0; i < len(prunes); i += most {
		end := min(i+most, len(prunes))
		if err := f.send(ctx, prunes[i:end]...); err != nil {
			return err
		}
		for _, r := range kept[i:end] {
			if err := f.store.SetRound(ctx, r, "pruned"); err != nil {
				return err
			}
		}
	}
	return nil
}
