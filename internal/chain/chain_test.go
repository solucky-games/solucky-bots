package chain

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/gagliardetto/solana-go"
)

var (
	devnet = NewProgram(solana.MustPublicKeyFromBase58("6yv7B7w4qEtTJXDtto2U3mYaCgZ1QxEsBZsBn9wFYnqW"))
	player = solana.MustPublicKeyFromBase58("AKnL4NNf3DGWZJS6cPknBuEGnVsV4A4m5tgebLHaRSZ9")
)

// The casino's own TypeScript client wrote testdata/instructions.json.
func TestInstructionsMatchTheCasinosClient(t *testing.T) {
	raw, err := os.ReadFile("testdata/instructions.json")
	if err != nil {
		t.Fatal(err)
	}
	var want map[string]struct {
		Data     string
		Accounts []string
	}
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}
	var red []int
	for n := 1; n < 100; n += 2 {
		red = append(red, n)
	}
	const minute = 29_960_000
	spin, day := devnet.Round(Roulette, minute), devnet.Round(Daily, 20_800)
	got := map[string]solana.Instruction{
		"buy_chips":           devnet.BuyChips(player, 2, 160_000_000),
		"sell_chips":          devnet.SellChips(player, 500, 1),
		"place_bets":          devnet.PlaceBets(player, minute, Stake{red, 20}, Stake{[]int{0}, 10}),
		"buy_tickets":         devnet.BuyTickets(player, Guess, 0, []uint32{7, 21_000_000}, 100),
		"close_round":         devnet.CloseRound(spin),
		"draw_round_roulette": devnet.DrawRound(Roulette, spin),
		"draw_round_daily":    devnet.DrawRound(Daily, day),
		"claim_bet":           devnet.ClaimBet(spin, player),
		"close_bet":           devnet.CloseBet(spin, player),
		"claim_prize":         devnet.ClaimPrize(day, 7, player),
		"close_ticket":        devnet.CloseTicket(day, 7),
		"prune_round":         devnet.PruneRound(spin),
	}
	if len(got) != len(want) {
		t.Fatalf("%d instructions to compare with %d", len(got), len(want))
	}
	for name, instruction := range got {
		data, _ := instruction.Data()
		if hex.EncodeToString(data) != want[name].Data {
			t.Errorf("%s data\n got %x\nwant %s", name, data, want[name].Data)
		}
		var accounts []string
		for _, account := range instruction.Accounts() {
			role := " r"
			if account.IsWritable {
				role = " w"
			}
			if account.IsSigner {
				role += "s"
			}
			accounts = append(accounts, account.PublicKey.String()+role)
		}
		if g, w := strings.Join(accounts, "\n"), strings.Join(want[name].Accounts, "\n"); g != w {
			t.Errorf("%s accounts\n got %s\nwant %s", name, g, w)
		}
	}
}

// The casino's own tests expect these amounts at $60.00 ± 0.30.
func TestCashierPrices(t *testing.T) {
	p := Price{Price: 6_000_000_000, Conf: 30_000_000, Exponent: -8, Published: 1_000}
	for cash, want := range map[uint64]uint64{10: 1_675_042, 100: 16_750_419, 900: 150_753_769, 8_000: 1_340_033_501} {
		if got := p.Cost(cash); got != want {
			t.Errorf("%d chips cost %d, want %d", cash, got, want)
		}
	}
	if got := p.Sale(100); got != 14_925_373 {
		t.Errorf("100 chips sell for %d", got)
	}
	if !p.Fresh(1_100) || p.Fresh(1_101) {
		t.Error("a price is fresh for 100 seconds")
	}
}

func TestPrizesOnlyCountFromTheProgramItself(t *testing.T) {
	data := make([]byte, 65)
	copy(data, tag("event:PrizeClaimed"))
	data[8], data[9], data[45], data[49] = byte(Roulette), 7, 42, 98
	copy(data[13:], player[:])
	line := "Program data: " + base64.StdEncoding.EncodeToString(data)
	id, other := devnet.ID.String(), solana.SystemProgramID.String()

	prizes := devnet.Prizes([]string{
		"Program " + id + " invoke [1]", "Program log: Instruction: ClaimBet",
		"Program " + other + " invoke [2]", line, "Program " + other + " success",
		line, "Program " + id + " consumed 9 of 10 compute units", "Program " + id + " success", line,
	})
	if len(prizes) != 1 || prizes[0] != (Prize{Roulette, 7, player, 42, 98}) {
		t.Errorf("got %+v", prizes)
	}
}

// A stand-in RPC: answer returns a method's result, or an error object.
func dial(t *testing.T, answer func(method string) (result, failed string)) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Method string }
		_ = json.NewDecoder(r.Body).Decode(&request)
		result, failed := answer(request.Method)
		if failed != "" {
			_, _ = w.Write([]byte(`{"error":` + failed + `}`))
			return
		}
		_, _ = w.Write([]byte(`{"result":` + result + `}`))
	}))
	t.Cleanup(server.Close)
	c, err := Dial(t.Context(), server.URL, devnet.ID, 1_000)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestLand(t *testing.T) {
	for name, test := range map[string]struct {
		status, sendError string
		check             func(error) bool
	}{
		"confirmed": {status: `{"confirmationStatus":"confirmed","err":null}`, check: func(err error) bool { return err == nil }},
		"refused on-chain": {status: `{"confirmationStatus":"finalized","err":{"InstructionError":[0,{"Custom":6005}]}}`,
			check: func(err error) bool { f := (*Failure)(nil); return errors.As(err, &f) && f.Code == 6005 }},
		"refused by its trial run": {sendError: `{"code":-32002,"message":"failed","data":{"err":{"InstructionError":[1,{"Custom":6090}]}}}`,
			check: func(err error) bool { f := (*Failure)(nil); return errors.As(err, &f) && f.Code == 6090 }},
		// A send that seems to fail may have landed all the same.
		"landed though the send failed": {status: `{"confirmationStatus":"confirmed","err":null}`,
			sendError: `{"code":-32002,"message":"failed","data":{"err":"AlreadyProcessed"}}`, check: func(err error) bool { return err == nil }},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := dial(t, func(method string) (string, string) {
				switch method {
				case "getGenesisHash":
					return `"local"`, ""
				case "getSignatureStatuses":
					return `{"value":[` + test.status + `]}`, ""
				default:
					return `"signature"`, test.sendError
				}
			})
			if err := c.Land(t.Context(), Tx{"signature", 100, "raw"}); !test.check(err) {
				t.Errorf("got %v", err)
			}
		})
	}
	// Read back after a restart: past its last block and nowhere to be found.
	t.Run("expired", func(t *testing.T) {
		t.Parallel()
		height := "120"
		c := dial(t, func(method string) (string, string) {
			switch method {
			case "getGenesisHash":
				return `"local"`, ""
			case "getBlockHeight":
				defer func() { height = "121" }()
				return height, ""
			case "getSignatureStatuses":
				return `{"value":[null]}`, ""
			}
			t.Errorf("unexpected %s", method)
			return "null", ""
		})
		if err := c.Land(t.Context(), Tx{Signature: "signature", LastValid: 100}); !errors.Is(err, ErrExpired) {
			t.Errorf("got %v", err)
		}
		if height != "121" {
			t.Error("gave up before the margin")
		}
	})
}

func TestDialRefusesOtherClusters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"result":"` + mainnetGenesis + `"}`))
	}))
	defer server.Close()
	if _, err := Dial(context.Background(), server.URL, devnet.ID, 10); err == nil {
		t.Error("connected to mainnet")
	}
}
