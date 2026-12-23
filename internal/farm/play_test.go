package farm

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gagliardetto/solana-go"

	"github.com/solucky-games/solucky-bots/internal/brain"
	"github.com/solucky-games/solucky-bots/internal/chain"
	"github.com/solucky-games/solucky-bots/internal/store"
)

// A lottery cat leaves out the numbers someone holds: the casino skips them
// without charging, so booking them would lose chips the cat still has.
func TestTicketsLeaveHeldNumbersOut(t *testing.T) {
	held := 1 // How many of the numbers asked about are taken, from the first.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			Method string
			Params []json.RawMessage
		}
		_ = json.NewDecoder(r.Body).Decode(&request)
		switch request.Method {
		case "getGenesisHash":
			_, _ = w.Write([]byte(`{"result":"a local chain"}`))
		case "getMultipleAccounts":
			var keys []string
			_ = json.Unmarshal(request.Params[0], &keys)
			value := []string{}
			for i := range keys {
				value = append(value, map[bool]string{true: `{"lamports":1,"data":["AA==","base64"]}`, false: "null"}[i < held])
			}
			_, _ = w.Write([]byte(`{"result":{"context":{"slot":1},"value":[` + strings.Join(value, ",") + `]}}`))
		default:
			_, _ = w.Write([]byte(`{"error":{"code":-32601,"message":"not here"}}`))
		}
	}))
	t.Cleanup(server.Close)
	client, err := chain.Dial(t.Context(), server.URL, solana.SystemProgramID, 1_000)
	if err != nil {
		t.Fatal(err)
	}
	f := New(nil, client, []byte("secret"), slog.New(slog.DiscardHandler))
	f.casino.config.MaxNumber = 1_000_000
	f.casino.games[chain.Daily] = chain.Game{TicketPrice: 100, FeeBps: 200}
	cat := store.Cat{Tag: store.Tag{ID: 1}, Strategy: brain.Strategy{DailyTickets: 3}}

	play, buy, err := f.choose(t.Context(), cat, chain.Daily, 1_000, 86_400*3, [100]int{})
	if err != nil || buy == nil || play.Stake != 200 || len(play.Numbers) != 2 || play.Bet != "2 tickets" {
		t.Fatalf("one held of 3: stake %d, numbers %v, bet %q, err %v", play.Stake, play.Numbers, play.Bet, err)
	}

	held = 3
	if _, buy, err = f.choose(t.Context(), cat, chain.Daily, 1_000, 86_400*3, [100]int{}); err != nil || buy != nil {
		t.Fatalf("all held: a buy %v, err %v", buy != nil, err)
	}
}
