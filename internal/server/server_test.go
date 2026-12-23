package server

import (
	"bufio"
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/gagliardetto/solana-go"

	"github.com/solucky-games/solucky-bots/internal/brain"
	"github.com/solucky-games/solucky-bots/internal/farm"
	"github.com/solucky-games/solucky-bots/internal/store"
)

// open starts a server with a farm that has no chain: it can give no
// starters, which is all these tests need of it.
func open(t *testing.T) (*httptest.Server, *farm.Farm) {
	t.Helper()
	db, err := store.Open(filepath.Join(t.TempDir(), "farm.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	quiet := slog.New(slog.DiscardHandler)
	f := farm.New(db, nil, []byte("a secret of at least thirty-two characters"), quiet)
	site := fstest.MapFS{
		"index.html": {Data: []byte(`<html><script>window.x = 1</script><script type="module" src="/_nuxt/a.js"></script></html>`)},
		"200.html":   {Data: []byte(`<html>the shell<script>window.x = 1</script></html>`)},
		"_nuxt/a.js": {Data: []byte(`console.log(1)`)},
	}
	s, err := New(db, f, nil, Options{Cluster: "localnet", Casino: "https://devnet.solucky.me", Site: site}, quiet)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(s.Handler())
	t.Cleanup(server.Close)
	return server, f
}

// person is a browser, with a wallet.
type person struct {
	t      *testing.T
	base   string
	client *http.Client
	key    ed25519.PrivateKey
}

func newPerson(t *testing.T, server *httptest.Server) *person {
	jar, _ := cookiejar.New(nil)
	_, key, _ := ed25519.GenerateKey(nil)
	return &person{t, server.URL, &http.Client{Jar: jar}, key}
}

func (p *person) address() string {
	return solana.PublicKeyFromBytes(p.key.Public().(ed25519.PublicKey)).String()
}

// call makes a request and decodes its answer into `into`, if given.
func (p *person) call(method, path string, body any, into any, headers ...string) int {
	p.t.Helper()
	var reader io.Reader
	if body != nil {
		data, _ := json.Marshal(body)
		reader = bytes.NewReader(data)
	}
	request, _ := http.NewRequest(method, p.base+path, reader)
	request.Header.Set("Content-Type", "application/json")
	for i := 0; i < len(headers); i += 2 {
		request.Header.Set(headers[i], headers[i+1])
	}
	response, err := p.client.Do(request)
	if err != nil {
		p.t.Fatal(err)
	}
	defer response.Body.Close()
	data, _ := io.ReadAll(response.Body)
	if into != nil {
		if err := json.Unmarshal(data, into); err != nil {
			p.t.Fatalf("%s %s: %v in %s", method, path, err, data)
		}
	}
	return response.StatusCode
}

func (p *person) signIn() {
	p.t.Helper()
	var nonce struct{ Message string }
	p.call("POST", "/api/session/nonce", map[string]string{"address": p.address()}, &nonce)
	signature := ed25519.Sign(p.key, []byte(nonce.Message))
	var session struct{ Address string }
	if status := p.call("POST", "/api/session", map[string]string{"address": p.address(), "signature": base64.StdEncoding.EncodeToString(signature)}, &session); status != 200 || session.Address != p.address() {
		p.t.Fatalf("sign-in: %d, %+v", status, session)
	}
}

type seenCat struct {
	ID           int64
	Name         string
	Status       string
	Mine         bool
	Instructions string
	Strategy     brain.Strategy
	Error        string
}

// A visitor who writes X-Real-IP is still one visitor, unless a proxy on this
// machine wrote it.
func TestRealIPFromThisMachineOnly(t *testing.T) {
	server, _ := open(t)
	signIn := func(from, realIP string) int {
		request := httptest.NewRequest(http.MethodPost, "/api/session/nonce", nil)
		request.RemoteAddr = from + ":4000"
		request.Header.Set("X-Real-IP", realIP)
		response := httptest.NewRecorder()
		server.Config.Handler.ServeHTTP(response, request)
		return response.Code
	}
	for i := range 21 { // The limit lets 20 through at once.
		if code := signIn("127.0.0.1", "10.0.0."+strconv.Itoa(i)); code == http.StatusTooManyRequests {
			t.Fatalf("a proxy here named visitor %d, but it was held back", i)
		}
	}
	codes := []int{}
	for i := range 21 {
		codes = append(codes, signIn("203.0.113.7", "10.0.1."+strconv.Itoa(i)))
	}
	if codes[19] == http.StatusTooManyRequests || codes[20] != http.StatusTooManyRequests {
		t.Fatalf("a stranger who named a new address each time got %v", codes)
	}
}

func TestOwners(t *testing.T) {
	server, _ := open(t)
	alice, bob, stranger := newPerson(t, server), newPerson(t, server), newPerson(t, server)

	var nobody any = "someone"
	if alice.call("GET", "/api/session", nil, &nobody); nobody != nil {
		t.Errorf("a session before signing in: %v", nobody)
	}
	var first, again struct{ Message string }
	alice.call("POST", "/api/session/nonce", map[string]string{"address": alice.address()}, &first)
	alice.call("POST", "/api/session/nonce", map[string]string{"address": alice.address()}, &again)
	if first.Message != again.Message || !strings.Contains(first.Message, alice.address()) || !strings.Contains(first.Message, "18 or older") ||
		!strings.HasPrefix(first.Message, strings.TrimPrefix(server.URL, "http://")+" wants you to sign in") {
		t.Errorf("the text to sign:\n%s\n%s", first.Message, again.Message)
	}
	// Bob signs Alice's text with his own key.
	forged := base64.StdEncoding.EncodeToString(ed25519.Sign(bob.key, []byte(first.Message)))
	if status := bob.call("POST", "/api/session", map[string]string{"address": alice.address(), "signature": forged}, nil); status != 401 {
		t.Errorf("a forged signature: %d", status)
	}
	alice.signIn()
	bob.signIn()

	var created seenCat
	cat := map[string]any{"strategy": map[string]any{"everyMinutes": 15, "stake": 10, "count": 3}, "seed": 7, "nameSeed": 3, "instructions": "  never on 13  "}
	if status := stranger.call("POST", "/api/cats", cat, nil); status != 401 {
		t.Errorf("a cat without signing in: %d", status)
	}
	if status := alice.call("POST", "/api/cats", cat, &created); status != 201 || !created.Mine || created.Instructions != "never on 13" ||
		created.Name != brain.Name(3) || created.Status != "new" || created.Strategy.EveryMinutes != 15 {
		t.Fatalf("a new cat: %d, %+v", status, created)
	}
	path := "/api/cats/" + strconv.FormatInt(created.ID, 10)
	cat["starter"] = true
	if status := alice.call("POST", "/api/cats", cat, nil); status != 409 {
		t.Errorf("free chips from a farm that has none: %d", status)
	}

	var seen seenCat
	if bob.call("GET", path, nil, &seen); seen.Mine || seen.Instructions != "" || seen.Name != created.Name {
		t.Errorf("Bob sees %+v", seen)
	}
	var refused seenCat
	if status := bob.call("PATCH", path, map[string]any{"paused": true}, &refused); status != 403 || refused.Error == "" {
		t.Errorf("Bob pauses Alice's cat: %d, %+v", status, refused)
	}
	if status := bob.call("POST", path+"/retire", nil, nil); status != 403 {
		t.Errorf("Bob retires Alice's cat: %d", status)
	}
	if status := alice.call("PATCH", path, map[string]any{"instructions": "x"}, nil, "Sec-Fetch-Site", "cross-site", "Origin", "https://evil.example"); status != 403 {
		t.Errorf("another site changes Alice's cat in her name: %d", status)
	}

	var changed seenCat
	if status := alice.call("PATCH", path, map[string]any{"strategy": map[string]any{"everyMinutes": 1, "stake": 10, "count": 3}}, &changed); status != 200 ||
		changed.Strategy.EveryMinutes != 5 || changed.Instructions != "never on 13" {
		t.Errorf("new settings: %d, %+v", status, changed)
	}
	if status := alice.call("PATCH", path, map[string]any{"paused": true}, nil); status != 409 {
		t.Errorf("paused a cat that waits for its chips: %d", status)
	}
	var retiring seenCat
	if alice.call("POST", path+"/retire", nil, &retiring); retiring.Status != "retiring" {
		t.Errorf("retired: %+v", retiring)
	}
	if status := alice.call("PATCH", path, map[string]any{"paused": false}, nil); status != 409 {
		t.Errorf("woke a retired cat: %d", status)
	}

	var draft struct {
		Strategy brain.Strategy
		Risk     string
		About    string
		Notes    []string
	}
	if bob.call("POST", "/api/strategies", map[string]any{"strategy": map[string]any{"everyMinutes": 15, "count": 1}}, &draft); draft.Risk != "moon" || draft.About == "" || draft.Notes == nil {
		t.Errorf("a draft: %+v", draft)
	}
	if status := bob.call("POST", "/api/strategies", map[string]any{"text": "careful"}, nil); status != 503 {
		t.Errorf("a text on a farm that cannot read: %d", status)
	}

	if alice.call("DELETE", "/api/session", nil, nil); alice.call("PATCH", path, map[string]any{"paused": true}, nil) != 401 {
		t.Error("still signed in after signing out")
	}
}

func TestSite(t *testing.T) {
	server, f := open(t)
	visitor := newPerson(t, server)
	for _, path := range []string{"/api/farm", "/api/cats", "/api/plays", "/api/market?range=all", "/api/race", "/api/games", "/api/presets", "/api/names?n=3"} {
		var answer any
		if status := visitor.call("GET", path, nil, &answer); status != 200 || answer == nil {
			t.Errorf("%s: %d, %v", path, status, answer)
		}
	}
	if status := visitor.call("GET", "/api/cats/99", nil, nil); status != 404 {
		t.Errorf("a cat that does not exist: %d", status)
	}

	get := func(path string) *http.Response {
		response, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { response.Body.Close() })
		return response
	}
	sum := sha256.Sum256([]byte("window.x = 1"))
	home := get("/")
	if csp := home.Header.Get("Content-Security-Policy"); !strings.Contains(csp, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'") || strings.Count(csp, "sha256-") != 1 {
		t.Errorf("the policy: %s", csp)
	}
	shell, _ := io.ReadAll(get("/cats/12").Body)
	if !strings.Contains(string(shell), "the shell") {
		t.Errorf("a page of the app: %s", shell)
	}
	if script := get("/_nuxt/a.js"); !strings.Contains(script.Header.Get("Cache-Control"), "immutable") {
		t.Errorf("a script is cached: %s", script.Header.Get("Cache-Control"))
	}
	if missing := get("/_nuxt/b.js"); missing.StatusCode != 404 {
		t.Errorf("a missing script: %d", missing.StatusCode)
	}

	live := get("/api/live")
	lines := bufio.NewReader(live.Body)
	if line, _ := lines.ReadString('\n'); !strings.HasPrefix(line, "retry:") {
		t.Fatalf("the live feed starts with %q", line)
	}
	f.Live.Cat(store.Cat{Tag: store.Tag{ID: 5, Name: "Sir Test"}, Instructions: "secret"})
	for {
		line, err := lines.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(line, "data: ") {
			if !strings.Contains(line, `"Sir Test"`) || strings.Contains(line, "secret") {
				t.Errorf("the live feed sent %s", line)
			}
			break
		}
	}
}

// One visitor cannot use up the sign-ins everyone shares; another still can.
func TestVisitorLimits(t *testing.T) {
	server, _ := open(t)
	p := newPerson(t, server)
	nonce := func(ip string) int {
		return p.call(http.MethodPost, "/api/session/nonce", map[string]string{"address": p.address()}, nil, "X-Real-IP", ip)
	}
	for i := range 20 {
		if code := nonce("203.0.113.1"); code != http.StatusOK {
			t.Fatalf("sign-in %d: %d", i+1, code)
		}
	}
	if code := nonce("203.0.113.1"); code != http.StatusTooManyRequests {
		t.Errorf("sign-in 21 from one visitor: got %d, want 429", code)
	}
	if code := nonce("203.0.113.2"); code != http.StatusOK {
		t.Errorf("sign-in from another visitor: got %d, want 200", code)
	}
}
