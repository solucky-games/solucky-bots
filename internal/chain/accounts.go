package chain

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math/bits"
	"strings"

	"github.com/gagliardetto/solana-go"
)

// maxAccount is how much of an account is read: all of every account but a
// lottery round, whose sold numbers follow its fields for up to 4 MB.
const maxAccount = 1_100

var (
	u16 = binary.LittleEndian.Uint16
	u32 = binary.LittleEndian.Uint32
	u64 = binary.LittleEndian.Uint64
)

// check refuses an account that is missing, of another type or cut short.
func check(data []byte, name string, size int) error {
	if len(data) < size || !bytes.Equal(data[:8], tag("account:"+name)) {
		return fmt.Errorf("not a %s account (%d bytes)", name, len(data))
	}
	return nil
}

// Status is where a round stands.
type Status uint8

const (
	Open Status = iota
	Closed
	Drawn
	Settled
)

type Round struct {
	Kind        Kind
	Period      uint32
	Status      Status
	TicketPrice uint64
	// Tickets sold, or calls that staked on a roulette round.
	Count uint32
	// TargetSlot draws the round once it has passed.
	TargetSlot uint64
	// Guess tickets with a lower index have already missed.
	Checked       uint32
	DrawnNumber   uint32
	WinningIndex  uint32
	WinningNumber uint32
	Winner        solana.PublicKey
	Payout        uint64
}

func DecodeRound(data []byte) (r Round, err error) {
	if err = check(data, "Round", 239); err != nil {
		return r, err
	}
	return Round{
		Kind: Kind(data[8]), Period: u32(data[9:]), Status: Status(data[13]), TicketPrice: u64(data[14:]), Count: u32(data[28:]),
		TargetSlot: u64(data[72:]), Checked: u32(data[80:]), DrawnNumber: u32(data[160:]), WinningIndex: u32(data[164:]),
		WinningNumber: u32(data[168:]), Winner: solana.PublicKeyFromBytes(data[172:204]), Payout: u64(data[206:]),
	}, nil
}

// Bet is a player's bets in one roulette round.
type Bet struct {
	Owner solana.PublicKey
	// Wins is what each number pays.
	Wins   [100]uint64
	Staked uint64
}

func DecodeBet(data []byte) (b Bet, err error) {
	if err = check(data, "Bet", 891); err != nil {
		return b, err
	}
	b.Owner = solana.PublicKeyFromBytes(data[40:72])
	for n := range b.Wins {
		b.Wins[n] = u64(data[74+8*n:])
	}
	b.Staked = u64(data[874:])
	return b, nil
}

type Ticket struct {
	Owner         solana.PublicKey
	Number, Index uint32
}

func DecodeTicket(data []byte) (t Ticket, err error) {
	if err = check(data, "Ticket", 91); err != nil {
		return t, err
	}
	return Ticket{Owner: solana.PublicKeyFromBytes(data[40:72]), Number: u32(data[72:]), Index: u32(data[76:])}, nil
}

// Purse is an owner's chips. Bonus chips play like the others but cannot be sold.
type Purse struct{ Chips, Bonus uint64 }

func DecodePurse(data []byte) (p Purse, err error) {
	if err = check(data, "Purse", 97); err != nil {
		return p, err
	}
	return Purse{Chips: u64(data[80:]), Bonus: u64(data[88:])}, nil
}

func (p Purse) Total() uint64 { return p.Chips + p.Bonus }

// Bank backs the roulette. It keeps `Held` for the bets still open.
type Bank struct{ Chips, Held uint64 }

func DecodeBank(data []byte) (b Bank, err error) {
	if err = check(data, "Bank", 25); err != nil {
		return b, err
	}
	return Bank{Chips: u64(data[8:]), Held: u64(data[16:])}, nil
}

type Game struct {
	TicketPrice  uint64
	FeeBps       uint16
	CurrentRound uint32
}

func DecodeGame(data []byte) (g Game, err error) {
	if err = check(data, "Game", 40); err != nil {
		return g, err
	}
	return Game{TicketPrice: u64(data[9:]), FeeBps: u16(data[17:]), CurrentRound: u32(data[27:])}, nil
}

type Config struct {
	// MaxNumber is the highest number on a ticket.
	MaxNumber uint32
	Paused    bool
}

func DecodeConfig(data []byte) (c Config, err error) {
	if err = check(data, "Config", 78); err != nil {
		return c, err
	}
	return Config{MaxNumber: u32(data[72:]), Paused: data[76] != 0}, nil
}

// DecodeCashier reads which chests are on sale: bit n for the chest with ID n.
func DecodeCashier(data []byte) (chests uint16, err error) {
	if err = check(data, "Cashier", 11); err != nil {
		return 0, err
	}
	return u16(data[8:]), nil
}

// DecodeClock reads the cluster's slot and Unix time, which the program judges rounds by.
func DecodeClock(data []byte) (slot uint64, unix int64, err error) {
	if len(data) < 40 {
		return 0, 0, fmt.Errorf("not the clock (%d bytes)", len(data))
	}
	return u64(data), int64(u64(data[32:])), nil
}

// Chest is a pack of chips the cashier sells: it costs its cash, and the rest is bonus.
type Chest struct {
	ID          uint8
	Chips, Cash uint64
}

// Chests a cat may buy, the largest first.
var Chests = []Chest{{3, 10_000, 8_000}, {2, 1_000, 900}, {1, 100, 100}}

// Price is what a SOL costs, in units of 10^Exponent dollars, give or take Conf.
type Price struct {
	Price, Conf uint64
	Exponent    int32
	Published   int64
}

func DecodePrice(data []byte) (p Price, err error) {
	if len(data) < 101 || data[40] != 1 {
		return p, fmt.Errorf("not a full price (%d bytes)", len(data))
	}
	p = Price{Price: u64(data[73:]), Conf: u64(data[81:]), Exponent: int32(u32(data[89:])), Published: int64(u64(data[93:]))}
	// 10^(9-exponent) has to fit in 64 bits; the SOL price has always had -8.
	if int64(p.Price) <= 0 || p.Conf >= p.Price || p.Exponent > 0 || p.Exponent < -10 {
		return p, fmt.Errorf("odd price: %+v", p)
	}
	return p, nil
}

// Fresh reports whether the cashier would trade at this price: at most 2
// minutes old, less 20 seconds to land the trade, and within 2%.
func (p Price) Fresh(now int64) bool {
	return now-p.Published <= 100 && p.Conf*50 <= p.Price
}

func (p Price) scale() uint64 {
	n := uint64(1)
	for range 9 - p.Exponent {
		n *= 10
	}
	return n
}

// Cost is the lamports the cashier asks for `cash` chips, rounded up.
func (p Price) Cost(cash uint64) uint64 {
	hi, lo := bits.Mul64(cash, p.scale())
	quotient, rest := bits.Div64(hi, lo, (p.Price-p.Conf)*100)
	if rest > 0 {
		quotient++
	}
	return quotient
}

// Sale is the lamports the cashier pays for chips, after its 10% fee, rounded down.
func (p Price) Sale(chips uint64) uint64 {
	hi, lo := bits.Mul64(chips*9_000, p.scale())
	quotient, _ := bits.Div64(hi, lo, (p.Price+p.Conf)*1_000_000)
	return quotient
}

// Prize is what a winner was paid.
type Prize struct {
	Kind   Kind
	Period uint32
	Winner solana.PublicKey
	Number uint32
	Payout uint64
}

// Prizes reads the prizes paid by a transaction from its logs. Only lines
// written while this program itself runs count: another program could print
// the same bytes. The logs of a failed transaction mean nothing.
func (p Program) Prizes(logs []string) (prizes []Prize) {
	for _, data := range p.events(logs, "PrizeClaimed", 65) {
		prizes = append(prizes, Prize{
			Kind: Kind(data[8]), Period: u32(data[9:]), Winner: solana.PublicKeyFromBytes(data[13:45]), Number: u32(data[45:]), Payout: u64(data[49:]),
		})
	}
	return prizes
}

func (p Program) events(logs []string, name string, size int) (found [][]byte) {
	id, mark := p.ID.String(), tag("event:"+name)
	var running []string
	for _, line := range logs {
		words := strings.Fields(line)
		if len(words) < 3 || words[0] != "Program" {
			continue
		}
		switch {
		case words[1] == "data:":
			data, err := base64.StdEncoding.DecodeString(words[2])
			if err == nil && len(running) > 0 && running[len(running)-1] == id && len(data) >= size && bytes.Equal(data[:8], mark) {
				found = append(found, data)
			}
		case words[2] == "invoke":
			running = append(running, words[1])
		case (words[2] == "success" || words[2] == "failed:") && len(running) > 0:
			running = running[:len(running)-1]
		}
	}
	return found
}
