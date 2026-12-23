package chain

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/gagliardetto/solana-go"
	"golang.org/x/time/rate"
)

const (
	devnetGenesis  = "EtWTRABZaYq6iMfeYKouRu166VU2xqa1wcaWoxPkrZBG"
	mainnetGenesis = "5eykt4UsFv8P8NJdTREpY1vzqKqZKvdpKuc147dw2N9d"
)

// Client is the farm's one connection to the cluster.
type Client struct {
	Program
	// Cluster is devnet or localnet. The farm runs nowhere else.
	Cluster string

	url          string
	http         http.Client
	calls, sends *rate.Limiter

	mu        sync.Mutex
	pending   map[string]*pending
	hash      solana.Hash
	lastValid uint64
	hashed    time.Time
}

type pending struct {
	tx   Tx
	sent time.Time
	done chan error
}

// Dial connects to an RPC, and refuses one that is not devnet's: only a local
// copy of the casino may run on another cluster. perSecond is how many
// requests the RPC takes; the public one takes 10.
func Dial(ctx context.Context, rpc string, program solana.PublicKey, perSecond float64) (*Client, error) {
	u, err := url.Parse(rpc)
	if err != nil {
		return nil, errors.New("RPC_URL is not a web address")
	}
	c := &Client{
		Program: NewProgram(program),
		url:     rpc,
		http:    http.Client{Timeout: 30 * time.Second},
		calls:   rate.NewLimiter(rate.Limit(perSecond), max(1, int(perSecond))),
		// The public RPC takes 40 transactions in 10 seconds.
		sends:   rate.NewLimiter(rate.Limit(perSecond*0.4), max(1, int(perSecond*0.4))),
		pending: map[string]*pending{},
	}
	var genesis string
	if err := c.call(ctx, &genesis, "getGenesisHash"); err != nil {
		return nil, err
	}
	ip := net.ParseIP(u.Hostname())
	switch {
	case genesis == devnetGenesis:
		c.Cluster = "devnet"
	case genesis != mainnetGenesis && (u.Hostname() == "localhost" || ip != nil && ip.IsLoopback()):
		c.Cluster = "localnet"
	default:
		return nil, errors.New("this RPC is not devnet's, and the farm only plays on devnet")
	}
	go c.confirm(ctx)
	return c, nil
}

// Account is an account as it was last confirmed.
type Account struct {
	Lamports uint64
	Data     []byte
}

// Accounts reads accounts in the order given. A missing one is nil.
func (c *Client) Accounts(ctx context.Context, keys ...solana.PublicKey) ([]*Account, error) {
	accounts := make([]*Account, 0, len(keys))
	for part := range slices.Chunk(keys, 100) {
		var out struct{ Value []*rawAccount }
		err := c.call(ctx, &out, "getMultipleAccounts", part, map[string]any{
			"encoding": "base64", "commitment": "confirmed", "dataSlice": map[string]int{"offset": 0, "length": maxAccount},
		})
		if err != nil {
			return nil, err
		}
		if len(out.Value) != len(part) {
			return nil, fmt.Errorf("getMultipleAccounts: %d accounts for %d addresses", len(out.Value), len(part))
		}
		for _, raw := range out.Value {
			account, err := raw.decode()
			if err != nil {
				return nil, err
			}
			accounts = append(accounts, account)
		}
	}
	return accounts, nil
}

type rawAccount struct {
	Lamports uint64
	Data     []string
}

func (r *rawAccount) decode() (*Account, error) {
	if r == nil {
		return nil, nil
	}
	if len(r.Data) == 0 {
		return nil, errors.New("an account came without its data")
	}
	data, err := base64.StdEncoding.DecodeString(r.Data[0])
	return &Account{r.Lamports, data}, err
}

// Bets finds every bet in a roulette round, strangers' included.
func (c *Client) Bets(ctx context.Context, round solana.PublicKey) (bets []Bet, err error) {
	accounts, err := c.find(ctx, 891, at(8, round[:]))
	for _, account := range accounts {
		if bet, err := DecodeBet(account.Data); err == nil {
			bets = append(bets, bet)
		}
	}
	return bets, err
}

// TicketAt finds the ticket sold at an index of a Guess round.
func (c *Client) TicketAt(ctx context.Context, round solana.PublicKey, index uint32) (Ticket, error) {
	accounts, err := c.find(ctx, 91, at(8, round[:]), at(76, []byte{byte(index), byte(index >> 8), byte(index >> 16), byte(index >> 24)}))
	if err != nil {
		return Ticket{}, err
	}
	if len(accounts) != 1 {
		return Ticket{}, fmt.Errorf("%d tickets at index %d", len(accounts), index)
	}
	return DecodeTicket(accounts[0].Data)
}

func at(offset int, data []byte) map[string]any {
	return map[string]any{"memcmp": map[string]any{
		"offset": offset, "bytes": base64.StdEncoding.EncodeToString(data), "encoding": "base64",
	}}
}

func (c *Client) find(ctx context.Context, size int, filters ...any) (accounts []*Account, err error) {
	var out []struct{ Account *rawAccount }
	err = c.call(ctx, &out, "getProgramAccounts", c.ID, map[string]any{
		"encoding": "base64", "commitment": "confirmed", "filters": append(filters, map[string]int{"dataSize": size}),
	})
	for _, found := range out {
		if account, err := found.Account.decode(); err == nil && account != nil {
			accounts = append(accounts, account)
		}
	}
	return accounts, err
}

// Airdrop asks the cluster's faucet for test SOL. A local validator gives
// it, and so do some RPC providers; devnet's own faucet is closed.
func (c *Client) Airdrop(ctx context.Context, to solana.PublicKey, lamports uint64) error {
	var signature string
	return c.call(ctx, &signature, "requestAirdrop", to, lamports)
}

// Logs returns the logs of the latest transactions that touched an address
// and took effect, the newest first.
func (c *Client) Logs(ctx context.Context, address solana.PublicKey, limit int) (logs [][]string, err error) {
	var signatures []struct {
		Signature string
		Err       json.RawMessage
	}
	err = c.call(ctx, &signatures, "getSignaturesForAddress", address, map[string]any{"limit": limit, "commitment": "confirmed"})
	if err != nil {
		return nil, err
	}
	for _, s := range signatures {
		if !isNull(s.Err) {
			continue
		}
		var tx *struct {
			Meta struct{ LogMessages []string }
		}
		err := c.call(ctx, &tx, "getTransaction", s.Signature, map[string]any{
			"encoding": "base64", "commitment": "confirmed", "maxSupportedTransactionVersion": 1,
		})
		if err != nil {
			return nil, err
		}
		if tx != nil {
			logs = append(logs, tx.Meta.LogMessages)
		}
	}
	return logs, nil
}

// Tx is a signed transaction. Sending the same one again is always safe.
// Signing another for the same bet is not: both could land.
type Tx struct {
	Signature string
	// LastValid is the last block height it can land at.
	LastValid uint64
	// raw is empty for a transaction read back after a restart: it can only be waited for.
	raw string
}

// Sign builds a transaction and signs it. The first signer pays its fee.
func (c *Client) Sign(ctx context.Context, signers []solana.PrivateKey, instructions ...solana.Instruction) (Tx, error) {
	hash, lastValid, err := c.blockhash(ctx)
	if err != nil {
		return Tx{}, err
	}
	tx, err := solana.NewTransaction(instructions, hash, solana.TransactionPayer(signers[0].PublicKey()))
	if err != nil {
		return Tx{}, err
	}
	_, err = tx.Sign(func(key solana.PublicKey) *solana.PrivateKey {
		i := slices.IndexFunc(signers, func(s solana.PrivateKey) bool { return s.PublicKey() == key })
		if i < 0 {
			return nil
		}
		return &signers[i]
	})
	if err != nil {
		return Tx{}, err
	}
	raw, err := tx.MarshalBinary()
	if err != nil {
		return Tx{}, err
	}
	return Tx{tx.Signatures[0].String(), lastValid, base64.StdEncoding.EncodeToString(raw)}, nil
}

func (c *Client) blockhash(ctx context.Context) (solana.Hash, uint64, error) {
	c.mu.Lock()
	hash, lastValid, age := c.hash, c.lastValid, time.Since(c.hashed)
	c.mu.Unlock()
	if age < 5*time.Second {
		return hash, lastValid, nil
	}
	var out struct {
		Value struct {
			Blockhash            solana.Hash
			LastValidBlockHeight uint64
		}
	}
	if err := c.call(ctx, &out, "getLatestBlockhash", confirmed); err != nil {
		return hash, 0, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.hash, c.lastValid, c.hashed = out.Value.Blockhash, out.Value.LastValidBlockHeight, time.Now()
	return c.hash, c.lastValid, nil
}

var confirmed = map[string]string{"commitment": "confirmed"}

// ErrExpired is a transaction that did not land in time, and never will.
var ErrExpired = errors.New("the transaction expired before it landed")

// Failure is a transaction the program or the runtime refused: it changed
// nothing but, at most, its fee.
type Failure struct {
	// Code is the program's error code, or 0 when the runtime refused it.
	Code   int
	Reason string
}

func (f *Failure) Error() string { return "the transaction failed: " + f.Reason }

// failure reads an error such as {"InstructionError":[0,{"Custom":6005}]}.
func failure(raw json.RawMessage) *Failure {
	f := &Failure{Reason: string(raw)}
	var parsed struct{ InstructionError []json.RawMessage }
	if json.Unmarshal(raw, &parsed) == nil && len(parsed.InstructionError) == 2 {
		var custom struct{ Custom int }
		if json.Unmarshal(parsed.InstructionError[1], &custom) == nil {
			f.Code = custom.Custom
		}
	}
	return f
}

func isNull(raw json.RawMessage) bool { return len(raw) == 0 || string(raw) == "null" }

// Land sends a transaction until the cluster confirms it. It returns nil once
// the transaction took effect, a *Failure if it was refused, and ErrExpired if
// it can no longer land. Any other error means nobody knows: Land it again.
func (c *Client) Land(ctx context.Context, tx Tx) error {
	p := &pending{tx: tx, done: make(chan error, 1)}
	if tx.raw != "" {
		if err := c.sends.Wait(ctx); err != nil {
			return err
		}
		if refused := (*Failure)(nil); errors.As(c.send(ctx, tx, false), &refused) {
			return refused // Its trial run failed, so the RPC never passed it on.
		}
		p.sent = time.Now()
	}
	c.mu.Lock()
	c.pending[tx.Signature] = p
	c.mu.Unlock()
	select {
	case err := <-p.done:
		return err
	case <-ctx.Done():
		c.mu.Lock()
		delete(c.pending, tx.Signature)
		c.mu.Unlock()
		return ctx.Err()
	}
}

func (c *Client) send(ctx context.Context, tx Tx, skipPreflight bool) error {
	var signature string
	err := c.call(ctx, &signature, "sendTransaction", tx.raw, map[string]any{
		"encoding": "base64", "preflightCommitment": "confirmed", "skipPreflight": skipPreflight,
	})
	var refused *rpcError
	if errors.As(err, &refused) {
		var data struct{ Err json.RawMessage }
		if json.Unmarshal(refused.Data, &data) == nil && !isNull(data.Err) {
			switch string(data.Err) {
			case `"BlockhashNotFound"`, `"AlreadyProcessed"`:
				// The RPC is a little behind, or it landed already.
			default:
				return failure(data.Err)
			}
		}
	}
	return err
}

// confirm follows every pending transaction: it asks for all their statuses
// at once and sends again the ones the cluster has not seen.
func (c *Client) confirm(ctx context.Context) {
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case <-time.After(800 * time.Millisecond):
		}
		c.mu.Lock()
		var waiting []*pending
		old := false
		for _, p := range c.pending {
			if len(waiting) < 256 {
				waiting = append(waiting, p)
				old = old || time.Since(p.sent) > 25*time.Second
			}
		}
		c.mu.Unlock()
		if len(waiting) == 0 {
			continue
		}
		// The height is read before the statuses, so a transaction missing
		// from them past its last block has not landed.
		var height uint64
		if old && c.call(ctx, &height, "getBlockHeight", confirmed) != nil {
			height = 0
		}
		signatures := make([]string, len(waiting))
		for i, p := range waiting {
			signatures[i] = p.tx.Signature
		}
		var out struct {
			Value []*struct {
				ConfirmationStatus string
				Err                json.RawMessage
			}
		}
		err := c.call(ctx, &out, "getSignatureStatuses", signatures, map[string]bool{"searchTransactionHistory": old})
		if err != nil || len(out.Value) != len(waiting) {
			continue
		}
		for i, p := range waiting {
			switch status := out.Value[i]; {
			case status != nil && status.ConfirmationStatus == "processed":
				// On one fork only, for now.
			case status != nil && isNull(status.Err):
				c.finish(p, nil)
			case status != nil:
				c.finish(p, failure(status.Err))
			case height > p.tx.LastValid+20: // 20 blocks for an RPC that lags behind another.
				c.finish(p, ErrExpired)
			case p.tx.raw != "" && time.Since(p.sent) > 3*time.Second && c.sends.Allow():
				p.sent = time.Now()
				_ = c.send(ctx, p.tx, true)
			}
		}
	}
}

func (c *Client) finish(p *pending, result error) {
	c.mu.Lock()
	delete(c.pending, p.tx.Signature)
	c.mu.Unlock()
	p.done <- result
}

type rpcError struct {
	Code    int
	Message string
	Data    json.RawMessage
}

func (e *rpcError) Error() string { return fmt.Sprintf("%s (%d)", e.Message, e.Code) }

// call makes one JSON-RPC request. It waits for its turn, and tries again
// while the RPC is busy or cannot be reached. Its errors never name the RPC's
// address, which can hold a key.
func (c *Client) call(ctx context.Context, out any, method string, params ...any) error {
	body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		return err
	}
	for wait := time.Second; ; wait *= 2 {
		if err := c.calls.Wait(ctx); err != nil {
			return err
		}
		pause, err := c.post(ctx, body, out)
		// A transaction is sent again by confirm, which knows whether it landed.
		if err == nil || pause == 0 || wait > 8*time.Second || method == "sendTransaction" {
			if err != nil {
				return fmt.Errorf("%s: %w", method, err)
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(max(wait, pause)):
		}
	}
}

// post makes the request once. With an error it also says how long to wait
// before trying again, or 0 when that would not help.
func (c *Client) post(ctx context.Context, body []byte, out any) (time.Duration, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.url, bytes.NewReader(body))
	if err != nil {
		return 0, errors.New("RPC_URL is not a web address")
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		if inner := (*url.Error)(nil); errors.As(err, &inner) {
			err = inner.Err // Without the address.
		}
		return time.Second, err
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusTooManyRequests || response.StatusCode >= 500 {
		seconds, _ := strconv.Atoi(response.Header.Get("Retry-After"))
		return time.Duration(min(max(seconds, 1), 30)) * time.Second, fmt.Errorf("the RPC answered %s", response.Status)
	}
	data, err := io.ReadAll(io.LimitReader(response.Body, 64<<20))
	if err != nil {
		return time.Second, err
	}
	var reply struct {
		Result json.RawMessage
		Error  *rpcError
	}
	if err := json.Unmarshal(data, &reply); err != nil {
		return 0, fmt.Errorf("the RPC answered %s without JSON", response.Status)
	}
	if reply.Error != nil {
		return 0, reply.Error
	}
	return 0, json.Unmarshal(reply.Result, out)
}
