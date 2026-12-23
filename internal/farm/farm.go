// Package farm runs the cats: it gives them chips, places their bets, draws
// and pays their rounds, and keeps the books in step with the chain.
package farm

import (
	"context"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"runtime/debug"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/gagliardetto/solana-go"

	"github.com/solucky-games/solucky-bots/internal/chain"
	"github.com/solucky-games/solucky-bots/internal/store"
)

const day = 86_400

// Farm is the cats and the wallet that keeps them.
type Farm struct {
	Live   Live
	store  *store.Store
	chain  *chain.Client
	secret []byte
	wallet solana.PrivateKey
	log    *slog.Logger
	rng    *rand.Rand // Only the play loop uses it.
	tasks  sync.WaitGroup
	bank   money

	mu     sync.Mutex
	casino casino
	halts  map[halt]bool
}

// casino is the casino and the farm's wallet as they were last read.
type casino struct {
	ahead    int64 // Seconds the cluster's clock is ahead of this machine's.
	config   chain.Config
	bank     chain.Bank
	games    [4]chain.Game
	price    chain.Price
	chests   uint16 // Those on sale, a bit each.
	lamports uint64 // In the farm's wallet.
}

// halt is a reason for no cat to bet, as the site shows it. The first one counts.
type halt string

const (
	mismatch halt = "The casino's program changed, and the farm has to learn it before anyone plays."
	missing  halt = "The casino is not open on this network."
	noRPC    halt = "Solana's test network is not answering. The cats wait."
	paused   halt = "The casino is closed for now."
	noFees   halt = "The farm ran out of SOL for its fees."
	behind   halt = "The last rounds are still being drawn. The cats wait for their results."
)

var halts = []halt{mismatch, missing, noRPC, paused, noFees, behind}

// New sets up a farm. Every wallet comes from the secret: losing it loses them all.
func New(db *store.Store, client *chain.Client, secret []byte, log *slog.Logger) *Farm {
	f := &Farm{
		store: db, chain: client, secret: secret, log: log, rng: rand.New(rand.NewPCG(rand.Uint64(), rand.Uint64())),
		halts: map[halt]bool{noRPC: true}, bank: money{retry: map[int64]int64{}},
	}
	f.wallet = f.key("farm")
	return f
}

func (f *Farm) key(name string) solana.PrivateKey {
	mac := hmac.New(sha256.New, f.secret)
	mac.Write([]byte(name))
	return solana.PrivateKey(ed25519.NewKeyFromSeed(mac.Sum(nil)))
}

func (f *Farm) catKey(id int64) solana.PrivateKey { return f.key("cat " + strconv.FormatInt(id, 10)) }

// Address is the farm's own wallet. It pays every fee and gives the starters.
func (f *Farm) Address() string { return f.wallet.PublicKey().String() }

// CatAddress is the wallet of the cat with an id.
func (f *Farm) CatAddress(id int64) string { return f.catKey(id).PublicKey().String() }

// Game is a game's prices, as the casino last said.
func (f *Farm) Game(kind chain.Kind) chain.Game { return f.look().games[kind] }

// Now is the time on the cluster's clock, which the program judges bets by.
func (f *Farm) Now() int64 { return time.Now().Unix() + f.look().ahead }

func (f *Farm) look() casino {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.casino
}

// Halted says why no cat bets right now, or nothing when they do.
func (f *Farm) Halted() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, reason := range halts {
		if f.halts[reason] {
			return string(reason)
		}
	}
	return ""
}

func (f *Farm) halt(reason halt, on bool) {
	f.mu.Lock()
	was := f.halts[reason]
	f.halts[reason] = on
	f.mu.Unlock()
	if on && !was {
		f.log.Error("betting stopped", "reason", string(reason))
	} else if was && !on {
		f.log.Info("betting can go on", "after", string(reason))
	}
}

// Run keeps the farm going until the context ends, then waits for what it
// started. Bets on their way are found again at the next start.
func (f *Farm) Run(ctx context.Context, houseCats int) {
	defer f.tasks.Wait()
	for { // Nothing works without the casino's state.
		err := f.read(ctx)
		if err == nil {
			break
		}
		f.log.Error("read the casino", "err", err)
		select {
		case <-ctx.Done():
			return
		case <-time.After(5 * time.Second):
		}
	}
	f.log.Info("the farm is open", "wallet", f.Address(), "lamports", f.look().lamports, "cluster", f.chain.Cluster)
	f.every(ctx, 5*time.Second, "read the casino", f.read)
	f.every(ctx, 2*time.Second, "settle", f.settle)
	f.every(ctx, 5*time.Minute, "prune", f.prune)
	f.every(ctx, 10*time.Minute, "reconcile", f.reconcile)
	f.recoverPlays(ctx)
	f.every(ctx, 2*time.Second, "play", f.play)
	f.tasks.Go(func() {
		f.recoverTransfers(ctx) // First, or a cat could get the same chips twice.
		f.every(ctx, 10*time.Second, "move chips", func(ctx context.Context) error { return f.moveChips(ctx, houseCats) })
	})
	<-ctx.Done()
}

// every runs a job over and over, with a pause in between.
func (f *Farm) every(ctx context.Context, pause time.Duration, name string, job func(context.Context) error) {
	once := func() (err error) {
		// A bug in one job must not take the site and the other jobs down.
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("panic: %v\n%s", r, debug.Stack())
			}
		}()
		return job(ctx)
	}
	f.tasks.Go(func() {
		for ctx.Err() == nil {
			if err := once(); err != nil && ctx.Err() == nil {
				f.log.Error(name, "err", err)
			}
			select {
			case <-ctx.Done():
			case <-time.After(pause):
			}
		}
	})
}

// read looks at everything the cats share: the clock, the games, the bank,
// the cashier, the price of SOL and the farm's wallet.
func (f *Farm) read(ctx context.Context) error {
	p := f.chain.Program
	accounts, err := f.chain.Accounts(ctx, append([]solana.PublicKey{
		chain.Clock, p.Config, p.Bank, p.Cashier, chain.SolPrice, f.wallet.PublicKey(),
	}, p.Games[:]...)...)
	f.halt(noRPC, err != nil)
	if err != nil {
		return err
	}
	// A casino that is not set up yet is no reason to distrust the program.
	for _, i := range []int{1, 2, 3, 6, 7, 8, 9} {
		if accounts[i] == nil {
			f.halt(missing, true)
			return errors.New("the casino has no config, bank, cashier or games")
		}
	}
	f.halt(missing, false)
	var c casino
	data := func(i int) []byte {
		if accounts[i] == nil {
			return nil
		}
		return accounts[i].Data
	}
	_, clock, err := chain.DecodeClock(data(0))
	c.ahead = clock - time.Now().Unix()
	problems := []error{err}
	decoded := func(err error) { problems = append(problems, err) }
	c.config, err = chain.DecodeConfig(data(1))
	decoded(err)
	c.bank, err = chain.DecodeBank(data(2))
	decoded(err)
	c.chests, err = chain.DecodeCashier(data(3))
	decoded(err)
	for kind := range c.games {
		c.games[kind], err = chain.DecodeGame(data(6 + kind))
		decoded(err)
	}
	if err := errors.Join(problems...); err != nil {
		f.halt(mismatch, true)
		return err
	}
	// Without a price nobody buys or sells chips, but the cats can play on.
	if c.price, err = chain.DecodePrice(data(4)); err != nil {
		f.log.Warn("no price of SOL", "err", err)
	}
	if accounts[5] != nil {
		c.lamports = accounts[5].Lamports
	}
	f.mu.Lock()
	f.casino = c
	f.mu.Unlock()
	f.halt(paused, c.config.Paused)
	f.halt(noFees, c.lamports < 5_000_000) // 1,000 transactions.
	return nil
}

// send signs instructions with the farm's wallet and lands them.
func (f *Farm) send(ctx context.Context, instructions ...solana.Instruction) error {
	tx, err := f.chain.Sign(ctx, []solana.PrivateKey{f.wallet}, instructions...)
	if err != nil {
		return err
	}
	err = f.chain.Land(ctx, tx)
	f.refused(err) // Stops the betting if the program has changed.
	return err
}

// broken are errors that mean the farm no longer speaks the program's
// language: betting on would lose chips in ways nobody planned.
var broken = []int{
	101, 102, // An unknown instruction, or arguments that do not parse.
	2006, 2012, 3005, 4100, // Wrong seeds, address, number of accounts or program.
	// A country, game, ticket, bet, purse or bank that is not right. Not 6006, a
	// number out of range: a Guess round keeps the limit it opened with.
	6007, 6023, 6024, 6025, 6058, 6084, 6091,
}

// refused reports whether an error means that a transaction changed nothing
// and never will. With any other error, nobody knows.
func (f *Farm) refused(err error) bool {
	failure := (*chain.Failure)(nil)
	if !errors.As(err, &failure) {
		return errors.Is(err, chain.ErrExpired)
	}
	if slices.Contains(broken, failure.Code) {
		f.halt(mismatch, true)
	}
	return true
}

// Live passes what happens on the farm on to everyone watching.
type Live struct {
	mu        sync.Mutex
	listeners map[chan []byte]bool
}

// maxListeners keeps the open connections within what a small server can hold.
const maxListeners = 1_000

// Listen returns a channel of events in JSON, and a function to stop. The
// channel closes when its listener falls too far behind. It is nil when too
// many people are watching.
func (l *Live) Listen() (<-chan []byte, func()) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.listeners) >= maxListeners {
		return nil, func() {}
	}
	if l.listeners == nil {
		l.listeners = map[chan []byte]bool{}
	}
	events := make(chan []byte, 64)
	l.listeners[events] = true
	return events, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.drop(events)
	}
}

func (l *Live) drop(events chan []byte) {
	if l.listeners[events] {
		delete(l.listeners, events)
		close(events)
	}
}

func (l *Live) send(event any) {
	data, err := json.Marshal(event)
	if err != nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	for events := range l.listeners {
		select {
		case events <- data:
		default:
			l.drop(events)
		}
	}
}

// Play tells everyone about a play, Cat about a cat, and round about a draw.
func (l *Live) Play(p store.Play) { l.send(map[string]any{"type": "play", "play": p}) }
func (l *Live) Cat(c store.Cat)   { l.send(map[string]any{"type": "cat", "cat": c}) }
func (l *Live) round(r store.Round, phase string) {
	l.send(map[string]any{"type": "round", "round": map[string]any{"game": r.Game.String(), "period": r.Period, "phase": phase, "number": r.Drawn}})
}
