package farm

import (
	"context"
	"math/rand/v2"

	"github.com/gagliardetto/solana-go"
	"github.com/gagliardetto/solana-go/programs/system"

	"github.com/solucky-games/solucky-bots/internal/brain"
	"github.com/solucky-games/solucky-bots/internal/chain"
	"github.com/solucky-games/solucky-bots/internal/store"
)

const (
	// StarterChips is what the farm gives a new cat.
	StarterChips = 500
	// reserve stays in a cat's wallet: opening a round borrows about ◎0.001 of
	// it for a moment (◎0.0026 at a local validator's rents).
	reserve = 3_000_000
	// purseRent opens a cat's purse, at a local validator's rents: devnet's are lower.
	purseRent = 1_600_000
	// keep is what the farm never gives away: it needs it for fees.
	keep = 50_000_000
	// smallest is what an account that does not exist yet must receive.
	smallest = 890_880
	// Below airdropBelow, the farm asks the cluster's faucet for airdropSize.
	airdropBelow, airdropSize = 2_000_000_000, 1_000_000_000
)

// money is what the loop that moves chips remembers between two turns.
type money struct {
	housed bool
	cursor int64           // The last cat whose wallet it looked at.
	retry  map[int64]int64 // When to try a cat again, after a failure.
	faucet int64           // When to ask the faucet again.
}

// StarterCost is about what a starter costs the farm, in lamports, or 0
// while nobody knows the price of SOL.
func (f *Farm) StarterCost() uint64 {
	c := f.look()
	if c.price.Price == 0 {
		return 0
	}
	return reserve + purseRent + StarterChips/100*withRoom(c.price.Cost(100))
}

// CanGive reports whether the farm can afford another starter.
func (f *Farm) CanGive() bool {
	cost := f.StarterCost()
	return cost > 0 && f.look().lamports >= cost+keep
}

// Lamports is what is in the farm's wallet.
func (f *Farm) Lamports() uint64 { return f.look().lamports }

// withRoom lets the price move by 1% before a purchase lands.
func withRoom(lamports uint64) uint64 { return lamports * 101 / 100 }

// moveChips gives cats their first chips, turns the SOL sent to them into
// chips, and cashes in the ones that retire. One at a time, so no cat ever
// has two transfers on their way.
func (f *Farm) moveChips(ctx context.Context, houseCats int) error {
	f.airdrop(ctx)
	if err := f.house(ctx, houseCats); err != nil {
		return err
	}
	if f.halted(mismatch) {
		return nil
	}
	waiting, err := f.store.Waiting(ctx, 200)
	if err != nil {
		return err
	}
	for _, cat := range waiting {
		switch {
		case f.bank.retry[cat.ID] > f.Now():
		case cat.Status == "retiring":
			f.try(ctx, cat, "retire a cat", f.retire)
		case cat.Starter && (cat.Status == "new" || cat.House):
			f.try(ctx, cat, "give a starter", f.give)
		}
	}
	return f.deposits(ctx)
}

// airdrop tops the farm's wallet up from the cluster's faucet: that SOL
// becomes every new cat's starter. While the faucet says no, it asks once an
// hour, and someone has to send SOL by hand.
func (f *Farm) airdrop(ctx context.Context) {
	now := f.Now()
	if f.look().lamports >= airdropBelow || now < f.bank.faucet {
		return
	}
	if err := f.chain.Airdrop(ctx, f.wallet.PublicKey(), airdropSize); err != nil {
		f.bank.faucet = now + 3_600
		f.log.Warn("the faucet gave no SOL: send some to the farm's wallet", "address", f.Address(), "err", err)
		return
	}
	f.bank.faucet = now + 60 // Time for it to land, and show in a read.
	f.log.Info("the faucet sent SOL", "lamports", airdropSize)
}

func (f *Farm) halted(reason halt) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.halts[reason]
}

// try does something with a cat's money, and leaves that cat alone for two
// minutes if it fails.
func (f *Farm) try(ctx context.Context, cat store.Cat, what string, do func(context.Context, store.Cat) error) {
	if err := do(ctx, cat); err != nil && ctx.Err() == nil {
		f.log.Warn(what, "cat", cat.ID, "err", err)
		f.bank.retry[cat.ID] = f.Now() + 120
	}
}

// house makes sure the farm has its own cats, as many of each kind, so there
// is always something to watch.
func (f *Farm) house(ctx context.Context, want int) error {
	if f.bank.housed {
		return nil
	}
	cats, err := f.store.HouseCats(ctx)
	if err != nil {
		return err
	}
	have := map[string]int{}
	for _, cat := range cats {
		have[cat.Strategy.Risk()]++
	}
	for i := range want {
		strategy := brain.Presets[i%len(brain.Presets)].Strategy
		if risk := strategy.Risk(); have[risk] > 0 {
			have[risk]--
			continue
		}
		_, err := f.store.Create(ctx, store.NewCat{
			Owner: f.Address(), House: true, Name: brain.Name(rand.Uint32()), Seed: rand.Uint32(), Strategy: strategy, Starter: true,
			At: f.Now(), Address: f.CatAddress,
		})
		if err != nil {
			return err
		}
	}
	f.bank.housed = true
	return nil
}

// give sends a cat its starter: SOL from the farm, and the chips bought with
// it, in one transaction. An owner's cat gets one in its life, a house cat
// one a day at most.
func (f *Farm) give(ctx context.Context, cat store.Cat) error {
	now, c := f.Now(), f.look()
	lent, last, err := f.store.Lent(ctx, cat.ID)
	if err != nil {
		return err
	}
	if !cat.House && lent > 0 || last >= now-now%day || !c.price.Fresh(now) || c.chests&(1<<1) == 0 || !f.CanGive() {
		return nil
	}
	key := f.catKey(cat.ID)
	owner := key.PublicKey()
	accounts, err := f.chain.Accounts(ctx, owner, f.chain.Purse(owner))
	if err != nil {
		return err
	}
	cost := withRoom(c.price.Cost(100))
	need := reserve + StarterChips/100*cost
	if accounts[1] == nil {
		need += purseRent
	}
	if accounts[0] != nil {
		need -= min(need, accounts[0].Lamports)
	}
	instructions := []solana.Instruction{system.NewTransferInstruction(need, f.wallet.PublicKey(), owner).Build()}
	for range StarterChips / 100 {
		instructions = append(instructions, f.chain.BuyChips(owner, 1, cost))
	}
	return f.start(ctx, store.Transfer{CatID: cat.ID, Kind: "starter", Chips: StarterChips, Lamports: int64(need)}, key, instructions...)
}

// start signs a transfer, saves it, then sends it and waits for its end.
func (f *Farm) start(ctx context.Context, t store.Transfer, cat solana.PrivateKey, instructions ...solana.Instruction) error {
	tx, err := f.chain.Sign(ctx, []solana.PrivateKey{f.wallet, cat}, instructions...)
	if err != nil {
		return err
	}
	t.Signature, t.LastValid, t.At = tx.Signature, tx.LastValid, f.Now()
	if t, err = f.store.StartTransfer(ctx, t); err != nil {
		return err
	}
	return f.finish(ctx, t, tx)
}

// finish waits for a transfer to be confirmed, and books it.
func (f *Farm) finish(ctx context.Context, t store.Transfer, tx chain.Tx) error {
	landing := f.chain.Land(ctx, tx)
	if landing != nil && !f.refused(landing) {
		return landing // The farm is stopping: the next start looks it up.
	}
	before, err := f.store.Cat(ctx, t.CatID)
	if err != nil {
		return err
	}
	cat, err := f.store.FinishTransfer(ctx, t, landing == nil)
	if err != nil {
		return err
	}
	if landing != nil {
		return landing
	}
	f.log.Info("chips moved", "cat", cat.ID, "kind", t.Kind, "chips", t.Chips, "lamports", t.Lamports)
	if cat.Status == "playing" && before.Status != "playing" {
		game, at := cat.Strategy.First(cat.ID, f.Now())
		if err := f.store.Schedule(ctx, cat.ID, game, at); err != nil {
			return err
		}
	}
	f.Live.Cat(cat)
	return nil
}

func (f *Farm) recoverTransfers(ctx context.Context) {
	transfers, err := f.store.PendingTransfers(ctx)
	if err != nil {
		f.log.Error("recover transfers", "err", err)
	}
	for _, t := range transfers {
		if err := f.finish(ctx, t, chain.Tx{Signature: t.Signature, LastValid: t.LastValid}); err != nil {
			f.log.Warn("a transfer did not land", "transfer", t.ID, "err", err)
		}
	}
}

// deposits looks at some of the cats' wallets each turn, and buys chips with
// the SOL that was sent to them.
func (f *Farm) deposits(ctx context.Context) error {
	const most = 200 // 2 requests. A thousand cats are seen every minute or so.
	cats, err := f.store.CatsIn(ctx, f.bank.cursor, most, "new", "playing", "paused", "broke")
	if err != nil {
		return err
	}
	f.bank.cursor = 0
	if len(cats) == most {
		f.bank.cursor = cats[most-1].ID
	}
	keys := make([]solana.PublicKey, len(cats))
	for i, cat := range cats {
		keys[i] = f.catKey(cat.ID).PublicKey()
	}
	wallets, err := f.chain.Accounts(ctx, keys...)
	if err != nil {
		return err
	}
	for i, cat := range cats {
		lamports := uint64(0)
		if wallets[i] != nil {
			lamports = wallets[i].Lamports
		}
		if int64(lamports) != cat.Lamports {
			if err := f.store.SetLamports(ctx, cat.ID, int64(lamports)); err != nil {
				return err
			}
		}
		if f.bank.retry[cat.ID] <= f.Now() {
			f.try(ctx, cat, "top up a cat", func(ctx context.Context, cat store.Cat) error { return f.topUp(ctx, cat, lamports) })
		}
	}
	return nil
}

// topUp buys as many chips as a cat's SOL is worth, the biggest chests first:
// they come with bonus chips.
func (f *Farm) topUp(ctx context.Context, cat store.Cat, lamports uint64) error {
	c, key := f.look(), f.catKey(cat.ID)
	kept := uint64(reserve + purseRent)
	if !c.price.Fresh(f.Now()) || lamports < kept+withRoom(c.price.Cost(100)) {
		return nil
	}
	var instructions []solana.Instruction
	var chips, spent uint64
	for _, chest := range chain.Chests {
		cost := withRoom(c.price.Cost(chest.Cash))
		for c.chests&(1<<chest.ID) != 0 && len(instructions) < 6 && kept+spent+cost <= lamports {
			instructions = append(instructions, f.chain.BuyChips(key.PublicKey(), chest.ID, cost))
			chips, spent = chips+chest.Chips, spent+cost
		}
	}
	if len(instructions) == 0 {
		return nil
	}
	return f.start(ctx, store.Transfer{CatID: cat.ID, Kind: "top-up", Chips: int64(chips), Lamports: int64(spent)}, key, instructions...)
}

// retire cashes a cat in once its last bets are over: it sells its chips,
// gives the farm its starter back, and sends the rest to its owner. Each turn
// takes the step the chain says comes next, so it can stop anywhere.
func (f *Farm) retire(ctx context.Context, cat store.Cat) error {
	if waiting, err := f.store.Unsettled(ctx, cat.ID); err != nil || waiting > 0 {
		return err
	}
	c, key := f.look(), f.catKey(cat.ID)
	wallet := key.PublicKey()
	owner, err := solana.PublicKeyFromBase58(cat.Owner)
	if err != nil {
		return err
	}
	accounts, err := f.chain.Accounts(ctx, wallet, f.chain.Purse(wallet), owner)
	if err != nil {
		return err
	}
	if accounts[1] != nil {
		purse, err := chain.DecodePurse(accounts[1].Data)
		if err != nil {
			return err
		}
		if purse.Chips > 0 {
			if !c.price.Fresh(f.Now()) {
				return nil
			}
			// Bonus chips cannot be sold: they go with the cat.
			sale := c.price.Sale(purse.Chips)
			return f.start(ctx, store.Transfer{CatID: cat.ID, Kind: "sold", Chips: -cat.Chips, Lamports: int64(sale)}, key,
				f.chain.SellChips(wallet, purse.Chips, sale*97/100))
		}
	}
	if accounts[0] != nil && accounts[0].Lamports > 0 {
		lent, _, err := f.store.Lent(ctx, cat.ID)
		if err != nil {
			return err
		}
		all := accounts[0].Lamports
		back := min(all, uint64(lent))
		if cat.House || accounts[2] == nil && all-back < smallest {
			back = all // Too little to open the owner's account with.
		}
		var instructions []solana.Instruction
		if back > 0 {
			instructions = append(instructions, system.NewTransferInstruction(back, wallet, f.wallet.PublicKey()).Build())
		}
		if all > back {
			instructions = append(instructions, system.NewTransferInstruction(all-back, wallet, owner).Build())
		}
		tx, err := f.chain.Sign(ctx, []solana.PrivateKey{f.wallet, key}, instructions...)
		if err != nil {
			return err
		}
		if err := f.chain.Land(ctx, tx); err != nil {
			return err
		}
		f.log.Info("a cat retired", "cat", cat.ID, "to the farm", back, "to its owner", all-back)
	}
	if err := f.store.SetLamports(ctx, cat.ID, 0); err != nil {
		return err
	}
	if _, err := f.store.Move(ctx, cat.ID, "retired", "retiring"); err != nil {
		return err
	}
	cat.Status = "retired"
	f.Live.Cat(cat)
	return nil
}

// reconcile compares every idle cat's chips with its purse. They only differ
// if the farm missed something, so it says so loudly, and follows the chain.
func (f *Farm) reconcile(ctx context.Context) error {
	for after := int64(0); ; {
		cats, err := f.store.CatsIn(ctx, after, 100, "playing", "paused", "broke")
		if err != nil || len(cats) == 0 {
			return err
		}
		after = cats[len(cats)-1].ID
		keys := make([]solana.PublicKey, len(cats))
		for i, cat := range cats {
			keys[i] = f.chain.Purse(f.catKey(cat.ID).PublicKey())
		}
		purses, err := f.chain.Accounts(ctx, keys...)
		if err != nil {
			return err
		}
		for i, cat := range cats {
			chips, err := f.chips(purses[i])
			if err != nil {
				return err
			}
			if chips == cat.Chips {
				continue
			}
			// A play or a transfer explains it, unless there is none.
			waiting, err := f.store.Unsettled(ctx, cat.ID)
			if err != nil {
				return err
			}
			again, err := f.store.Cat(ctx, cat.ID)
			if err != nil {
				return err
			}
			if waiting > 0 || again.Chips != cat.Chips || again.Plays != cat.Plays {
				continue
			}
			f.log.Error("a cat's chips do not match the chain", "cat", cat.ID, "farm", cat.Chips, "chain", chips)
			if err := f.store.Fix(ctx, cat, chips, f.Now()); err != nil {
				return err
			}
		}
	}
}
