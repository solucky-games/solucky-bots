// Package chain speaks to the S☉Lucky program on Solana: its addresses,
// instructions, accounts and events, and the RPC that carries them.
//
// The layouts follow the program's source (programs/solucky in the casino's
// repository). The program ID is a setting, because the devnet program and the
// one its IDL names are not the same.
package chain

import (
	"crypto/sha256"
	"encoding/binary"
	"slices"

	"github.com/gagliardetto/solana-go"
)

// Kind is one of the casino's games, as the program numbers them.
type Kind uint8

const (
	Daily Kind = iota
	Hourly
	Guess
	Roulette
)

var kindNames = []string{"daily", "hourly", "guess", "roulette"}

func (k Kind) String() string { return kindNames[k] }

// ParseKind finds a game by its name.
func ParseKind(name string) (Kind, bool) {
	i := slices.Index(kindNames, name)
	return Kind(max(i, 0)), i >= 0
}

// Seconds is how long a round lasts, or 0 for Guess, whose rounds run until
// someone finds the number.
func (k Kind) Seconds() int64 { return []int64{86_400, 3_600, 0, 60}[k] }

// Fixed accounts the program reads.
var (
	Clock      = solana.MustPublicKeyFromBase58("SysvarC1ock11111111111111111111111111111111")
	SlotHashes = solana.MustPublicKeyFromBase58("SysvarS1otHashes111111111111111111111111111")
	// SolPrice is Pyth's SOL/USD price.
	SolPrice = solana.MustPublicKeyFromBase58("7UVimffxr9ow1uXYxsr4LHAcV58mLzhmwaeKvJ1pjLiE")
)

// Program is the casino at one address.
type Program struct {
	ID, Config, Cashier, Bank solana.PublicKey
	Games                     [4]solana.PublicKey
}

func NewProgram(id solana.PublicKey) Program {
	p := Program{ID: id}
	p.Config = p.address("config")
	p.Cashier = p.address("cashier")
	p.Bank = p.address("bank")
	for k := range p.Games {
		p.Games[k] = p.address("game", []byte{byte(k)})
	}
	return p
}

func (p Program) address(name string, seeds ...[]byte) solana.PublicKey {
	key, _, err := solana.FindProgramAddress(append([][]byte{[]byte(name)}, seeds...), p.ID)
	if err != nil {
		panic(err) // No bump works: about 1 address in 2^255.
	}
	return key
}

func (p Program) Round(kind Kind, period uint32) solana.PublicKey {
	return p.address("round", []byte{byte(kind)}, binary.LittleEndian.AppendUint32(nil, period))
}

// Purse holds an owner's chips.
func (p Program) Purse(owner solana.PublicKey) solana.PublicKey {
	return p.address("purse", owner[:])
}

// Bet is everything an owner staked in one roulette round.
func (p Program) Bet(round, owner solana.PublicKey) solana.PublicKey {
	return p.address("bet", round[:], owner[:])
}

func (p Program) Ticket(round solana.PublicKey, number uint32) solana.PublicKey {
	return p.address("ticket", round[:], binary.LittleEndian.AppendUint32(nil, number))
}

// Stake is chips on some of the roulette's numbers, 0 to 99. They all win the same.
type Stake struct {
	Numbers []int
	Chips   uint64
}

func (p Program) BuyChips(owner solana.PublicKey, chest uint8, maxLamports uint64) solana.Instruction {
	return p.instruction("buy_chips", binary.LittleEndian.AppendUint64([]byte{chest}, maxLamports),
		signs(owner), reads(p.Config), writes(p.Cashier), writes(p.Purse(owner)), reads(SolPrice), reads(solana.SystemProgramID))
}

func (p Program) SellChips(owner solana.PublicKey, chips, minLamports uint64) solana.Instruction {
	return p.instruction("sell_chips", words(chips, minLamports),
		signs(owner), writes(p.Cashier), writes(p.Purse(owner)), reads(SolPrice))
}

// PlaceBets stakes on the roulette's round of that minute, and opens it if
// nobody has. Every call adds to the owner's bet: signing a second copy of a
// bet stakes twice.
func (p Program) PlaceBets(owner solana.PublicKey, minute uint32, stakes ...Stake) solana.Instruction {
	data := binary.LittleEndian.AppendUint32(nil, minute)
	data = binary.LittleEndian.AppendUint32(data, uint32(len(stakes)))
	for _, stake := range stakes {
		var mask [2]uint64
		for _, n := range stake.Numbers {
			mask[n/64] |= 1 << (n % 64)
		}
		data = append(data, words(mask[0], mask[1], stake.Chips)...)
	}
	data = append(data, 0, 0) // No country: the site then shows none.
	round := p.Round(Roulette, minute)
	return p.instruction("place_bets", data,
		signs(owner), writes(p.Purse(owner)), writes(p.Cashier), reads(p.Config), writes(p.Games[Roulette]), writes(p.Bank),
		writes(round), writes(p.Bet(round, owner)), reads(solana.SystemProgramID))
}

// BuyTickets buys numbers in a lottery or in Guess. A number someone holds is
// skipped and not charged.
func (p Program) BuyTickets(owner solana.PublicKey, kind Kind, period uint32, numbers []uint32, maxPrice uint64) solana.Instruction {
	round := p.Round(kind, period)
	data := binary.LittleEndian.AppendUint32([]byte{byte(kind)}, period)
	data = binary.LittleEndian.AppendUint32(data, uint32(len(numbers)))
	accounts := []*solana.AccountMeta{
		signs(owner), writes(p.Purse(owner)), writes(p.Cashier), reads(p.Config), reads(p.Games[kind]), writes(round), reads(solana.SystemProgramID),
	}
	for _, n := range numbers {
		data = binary.LittleEndian.AppendUint32(data, n)
		accounts = append(accounts, writes(p.Ticket(round, n)))
	}
	data = append(data, 0, 0)
	return p.instruction("buy_tickets", append(data, words(maxPrice)...), accounts...)
}

// CloseRound pins the slot, 8 ahead, whose hash will draw a finished round.
func (p Program) CloseRound(round solana.PublicKey) solana.Instruction {
	return p.instruction("close_round", nil, writes(round), reads(SlotHashes))
}

// DrawRound draws a closed round once its slot has passed.
func (p Program) DrawRound(kind Kind, round solana.PublicKey) solana.Instruction {
	bank := reads(p.ID) // How Anchor is told that an optional account is left out.
	if kind == Roulette {
		bank = writes(p.Bank)
	}
	return p.instruction("draw_round", nil, writes(round), writes(p.Games[kind]), reads(SlotHashes), bank)
}

// ClaimBet pays a winning bet into its owner's purse and closes it.
func (p Program) ClaimBet(round, owner solana.PublicKey) solana.Instruction {
	return p.instruction("claim_bet", nil,
		writes(round), writes(p.Bet(round, owner)), writes(p.Purse(owner)), writes(p.Cashier), writes(p.Bank))
}

// CloseBet closes a bet that lost: its rent goes back to the cashier.
func (p Program) CloseBet(round, owner solana.PublicKey) solana.Instruction {
	return p.instruction("close_bet", nil, reads(round), writes(p.Bet(round, owner)), writes(p.Cashier))
}

// ClaimPrize pays a drawn lottery's or Guess round's winning ticket.
func (p Program) ClaimPrize(round solana.PublicKey, number uint32, owner solana.PublicKey) solana.Instruction {
	return p.instruction("claim_prize", nil, writes(round), reads(p.Ticket(round, number)), writes(p.Purse(owner)))
}

// CloseTicket closes a ticket of a settled round: its rent goes back to the cashier.
func (p Program) CloseTicket(round solana.PublicKey, number uint32) solana.Instruction {
	return p.instruction("close_ticket", nil, reads(round), writes(p.Ticket(round, number)), writes(p.Cashier))
}

// PruneRound closes a settled roulette round an hour after it ended.
func (p Program) PruneRound(round solana.PublicKey) solana.Instruction {
	return p.instruction("prune_round", nil, writes(round), writes(p.Cashier))
}

func (p Program) instruction(name string, data []byte, accounts ...*solana.AccountMeta) solana.Instruction {
	return solana.NewInstruction(p.ID, accounts, append(tag("global:"+name), data...))
}

func reads(key solana.PublicKey) *solana.AccountMeta  { return solana.NewAccountMeta(key, false, false) }
func writes(key solana.PublicKey) *solana.AccountMeta { return solana.NewAccountMeta(key, true, false) }
func signs(key solana.PublicKey) *solana.AccountMeta  { return solana.NewAccountMeta(key, true, true) }

// tag is Anchor's 8-byte mark for an instruction, an account or an event.
func tag(name string) []byte {
	sum := sha256.Sum256([]byte(name))
	return sum[:8]
}

func words(values ...uint64) (data []byte) {
	for _, v := range values {
		data = binary.LittleEndian.AppendUint64(data, v)
	}
	return data
}
