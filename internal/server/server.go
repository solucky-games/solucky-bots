// Package server is the farm's site and its API, as web/app/utils/api.ts
// describes it.
package server

import (
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"golang.org/x/time/rate"

	"github.com/solucky-games/solucky-bots/internal/brain"
	"github.com/solucky-games/solucky-bots/internal/chain"
	"github.com/solucky-games/solucky-bots/internal/farm"
	"github.com/solucky-games/solucky-bots/internal/store"
)

const (
	day = 86_400
	// minPlays is how many settled plays a cat needs to be ranked.
	minPlays = 50
	// Free starters a day: for one owner, and for everyone. Anyone can make
	// wallets, so the second is what really protects the farm's SOL.
	ownStarters, allStarters = 1, 10
	// Texts read by Claude a day: for one owner, and for everyone.
	ownTexts, allTexts = 10, 100
	catsAnHour         = 30
	maxText            = 600
	// For one visitor: free starters a day, and tabs watching the live feed.
	visitorStarters, visitorTabs = 2, 10
)

// Options are the server's settings.
type Options struct {
	Cluster string // devnet or localnet
	Casino  string // The casino's site, where a cat has a page.
	// PublicURL is the site's address, such as https://cats.example. Without
	// it, sign-in trusts the request's host.
	PublicURL string
	// Site is the built web app.
	Site fs.FS
	// Railway puts the site behind Railway's proxy, which sets X-Real-IP itself.
	Railway bool
}

// Server answers the site's requests.
type Server struct {
	store  *store.Store
	farm   *farm.Farm
	writer *brain.Writer // nil: settings are made by hand only.
	opts   Options
	log    *slog.Logger
	csp    string

	logins logins
	limits limits
	mu     sync.Mutex
	cache  map[string]cached
}

// limits keeps one visitor from using up what everyone shares: sign-ins, the
// texts Claude reads, free starters and the live feed. A visitor is an IP
// address: weak, since a phone network shares one and a botnet has many, but
// it stops one script.
// ponytail: forgets every rate once it holds 10,000; an expiring cache if visitors outgrow it.
type limits struct {
	mu    sync.Mutex
	rates map[string]*rate.Limiter
	open  map[string]int
}

// allow takes one of burst requests, which come back one every so often.
func (l *limits) allow(key string, every time.Duration, burst int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.rates) >= 10_000 {
		clear(l.rates)
	}
	limiter := l.rates[key]
	if limiter == nil {
		limiter = rate.NewLimiter(rate.Every(every), burst)
		l.rates[key] = limiter
	}
	return limiter.Allow()
}

// enter counts a connection, unless most are open already. leave when it ends.
func (l *limits) enter(key string, most int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.open[key] >= most {
		return false
	}
	l.open[key]++
	return true
}

func (l *limits) leave(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.open[key]--; l.open[key] <= 0 {
		delete(l.open, key)
	}
}

type cached struct {
	at    time.Time
	value any
}

// New sets up the server. writer may be nil.
func New(db *store.Store, f *farm.Farm, writer *brain.Writer, opts Options, log *slog.Logger) (*Server, error) {
	s := &Server{store: db, farm: f, writer: writer, opts: opts, log: log, cache: map[string]cached{}, logins: logins{pending: map[string]login{}},
		limits: limits{rates: map[string]*rate.Limiter{}, open: map[string]int{}}}
	var err error
	s.csp, err = policy(opts.Site)
	return s, err
}

// Handler is every route, behind a guard against requests other sites make
// in their visitors' name.
func (s *Server) Handler() http.Handler {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	// Who a request comes from, for the limits. Railway's proxy sets X-Real-IP
	// itself. Elsewhere only a proxy on this machine may, and any other
	// connection counts by its own address, since a visitor can write the
	// header. Never X-Forwarded-For, for the same reason.
	r.RemoteIPHeaders = []string{"X-Real-IP"}
	proxies := []string{"127.0.0.0/8", "::1"}
	if s.opts.Railway {
		r.TrustedPlatform, proxies = "X-Real-IP", nil
	}
	if err := r.SetTrustedProxies(proxies); err != nil {
		panic(err)
	}
	r.Use(gin.CustomRecovery(func(c *gin.Context, err any) {
		s.fail(c, fmt.Errorf("panic: %v", err))
	}))
	r.GET("/healthz", func(c *gin.Context) {
		if err := s.store.Ping(c.Request.Context()); err != nil {
			s.fail(c, err)
			return
		}
		c.String(http.StatusOK, "ok")
	})
	api := r.Group("/api", s.who, func(c *gin.Context) { c.Header("Cache-Control", "no-store") })
	api.GET("/farm", s.getFarm)
	api.GET("/cats", s.getCats)
	api.GET("/cats/:id", s.getCat)
	api.GET("/cats/:id/history", s.getHistory)
	api.GET("/plays", s.getPlays)
	api.GET("/market", s.getMarket)
	api.GET("/race", s.getRace)
	api.GET("/games", s.getGames)
	api.GET("/presets", s.getPresets)
	api.GET("/names", s.getNames)
	api.GET("/live", s.getLive)
	api.GET("/session", s.getSession)
	api.POST("/session/nonce", s.signInLimit, s.postNonce)
	api.POST("/session", s.signInLimit, s.postSession)
	api.DELETE("/session", s.deleteSession)
	api.POST("/strategies", s.postStrategy)
	api.POST("/cats", s.postCat)
	api.PATCH("/cats/:id", s.patchCat)
	api.POST("/cats/:id/retire", s.retireCat)
	r.NoRoute(s.static)
	return http.NewCrossOriginProtection().Handler(r)
}

// fail answers a request that went wrong on the farm's side. What went wrong
// stays in the logs: it can name an RPC's address, which can hold a key.
func (s *Server) fail(c *gin.Context, err error) {
	s.log.Error("request", "method", c.Request.Method, "path", c.FullPath(), "err", err)
	refuse(c, http.StatusInternalServerError, "Something went wrong on the farm. Try again in a moment.")
}

// refuse answers a request the farm will not do, in words for the visitor.
func refuse(c *gin.Context, status int, message string) {
	c.AbortWithStatusJSON(status, gin.H{"error": message})
}

// read decodes a small JSON body.
func read(c *gin.Context, into any) bool {
	err := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)).Decode(into)
	if err != nil {
		refuse(c, http.StatusBadRequest, "The farm could not read that request.")
	}
	return err == nil
}

// remember keeps an answer that is slow to make for a while. Its keys come
// from a short list, so the cache stays small.
func remember[T any](s *Server, key string, keep time.Duration, make func() (T, error)) (T, error) {
	s.mu.Lock()
	item, ok := s.cache[key]
	s.mu.Unlock()
	if ok && time.Since(item.at) < keep {
		return item.value.(T), nil
	}
	value, err := make()
	if err == nil {
		s.mu.Lock()
		s.cache[key] = cached{time.Now(), value}
		s.mu.Unlock()
	}
	return value, err
}

// spans are the ranges the charts and the market can show. 0 is all time.
var spans = map[string]int64{"24h": day, "7d": 7 * day, "30d": 30 * day, "all": 0}

// since reads a range, or takes the default one.
func (s *Server) since(c *gin.Context, fallback string) (since, now int64, name string) {
	name = c.DefaultQuery("range", fallback)
	span, ok := spans[name]
	if !ok {
		name, span = fallback, spans[fallback]
	}
	now = s.farm.Now()
	if span > 0 {
		since = now - span
	}
	return since, now, name
}

func number(c *gin.Context, name string, fallback, most int64) int64 {
	n, err := strconv.ParseInt(c.Query(name), 10, 64)
	if err != nil || n <= 0 {
		return fallback
	}
	return min(n, most)
}

func (s *Server) getFarm(c *gin.Context) {
	ctx, now := c.Request.Context(), s.farm.Now()
	totals, err := remember(s, "totals", 10*time.Second, func() (store.Totals, error) { return s.store.Totals(ctx, now) })
	if err != nil {
		s.fail(c, err)
		return
	}
	_, given, err := s.store.Starters(ctx, "", now)
	if err != nil {
		s.fail(c, err)
		return
	}
	left := 0
	if s.farm.CanGive() {
		left = max(0, allStarters-given)
	}
	c.JSON(http.StatusOK, struct {
		store.Totals
		Address      string `json:"address"`
		Halted       string `json:"halted"`
		StartersLeft int    `json:"startersLeft"`
		StarterChips int    `json:"starterChips"`
		Writer       bool   `json:"writer"`
		Cluster      string `json:"cluster"`
		Casino       string `json:"casino"`
		MinPlays     int    `json:"minPlays"`
	}{totals, s.farm.Address(), s.farm.Halted(), left, farm.StarterChips, s.writer != nil, s.opts.Cluster, s.opts.Casino, minPlays})
}

func (s *Server) getCats(c *gin.Context) {
	owner := c.Query("owner")
	if len(owner) > 50 {
		refuse(c, http.StatusBadRequest, "That is not a Solana address.")
		return
	}
	cats, err := s.store.Cats(c.Request.Context(), owner, int(number(c, "limit", 60, 200)))
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, cats)
}

// catPage is a cat with what its page shows. Its owner also sees what they wrote.
type catPage struct {
	store.Cat
	Strategy     brain.Strategy `json:"strategy"`
	NextPlayAt   int64          `json:"nextPlayAt"`
	Mine         bool           `json:"mine"`
	Instructions string         `json:"instructions"`
	Lamports     int64          `json:"lamports"`
}

func page(cat store.Cat, visitor string) catPage {
	p := catPage{Cat: cat, Strategy: cat.Strategy, Mine: visitor != "" && visitor == cat.Owner, Lamports: cat.Lamports}
	if p.Mine {
		p.Instructions = cat.Instructions
	}
	if cat.Status == "playing" {
		p.NextPlayAt = cat.NextAt
	}
	return p
}

// cat finds the cat a route names.
func (s *Server) cat(c *gin.Context) (store.Cat, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		refuse(c, http.StatusNotFound, store.ErrNotFound.Error())
		return store.Cat{}, false
	}
	cat, err := s.store.Cat(c.Request.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		refuse(c, http.StatusNotFound, "There is no such cat.")
	} else if err != nil {
		s.fail(c, err)
	}
	return cat, err == nil
}

func (s *Server) getCat(c *gin.Context) {
	if cat, ok := s.cat(c); ok {
		c.JSON(http.StatusOK, page(cat, visitor(c)))
	}
}

func (s *Server) getHistory(c *gin.Context) {
	cat, ok := s.cat(c)
	if !ok {
		return
	}
	since, now, _ := s.since(c, "24h")
	history, err := s.store.History(c.Request.Context(), cat, since, now)
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, history)
}

func game(c *gin.Context) (string, bool) {
	name := c.Query("game")
	if name == "all" {
		name = ""
	}
	if _, known := chain.ParseKind(name); name != "" && !known {
		refuse(c, http.StatusBadRequest, "There is no such game.")
		return "", false
	}
	return name, true
}

func (s *Server) getPlays(c *gin.Context) {
	plays, err := s.store.Plays(c.Request.Context(), number(c, "cat", 0, 1<<62), number(c, "before", 0, 1<<62), int(number(c, "limit", 30, 100)))
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, plays)
}

// sorts rank the market, best first.
var sorts = map[string]func(store.Ranked) float64{
	"return": func(r store.Ranked) float64 { return float64(r.Period.Won) / float64(max(r.Period.Staked, 1)) },
	"profit": func(r store.Ranked) float64 { return float64(r.Period.Won - r.Period.Staked) },
	"wins":   func(r store.Ranked) float64 { return float64(r.Period.Wins) },
}

func (s *Server) getMarket(c *gin.Context) {
	name, ok := game(c)
	if !ok {
		return
	}
	risk := c.Query("risk")
	if risk == "all" {
		risk = ""
	}
	value := sorts[c.DefaultQuery("sort", "return")]
	if value == nil {
		value = sorts["return"]
	}
	ctx := c.Request.Context()
	since, now, span := s.since(c, "7d")
	list, err := remember(s, "market "+span+" "+name, 30*time.Second, func() ([]store.Ranked, error) { return s.store.Market(ctx, name, since, now) })
	if err != nil {
		s.fail(c, err)
		return
	}
	ranked, rookies := []store.Ranked{}, []store.Ranked{}
	for _, r := range list {
		switch {
		case risk != "" && r.Risk != risk:
		case r.Plays >= minPlays && r.Period.Plays > 0:
			ranked = append(ranked, r)
		case r.Plays < minPlays && (name == "" || r.Period.Plays > 0):
			rookies = append(rookies, r)
		}
	}
	slices.SortStableFunc(ranked, func(a, b store.Ranked) int { return cmp.Or(cmp.Compare(value(b), value(a)), cmp.Compare(a.ID, b.ID)) })
	for i := range ranked {
		ranked[i].Rank = i + 1
	}
	slices.SortStableFunc(rookies, func(a, b store.Ranked) int { return cmp.Or(cmp.Compare(b.Plays, a.Plays), cmp.Compare(b.ID, a.ID)) })
	c.JSON(http.StatusOK, gin.H{"ranked": ranked[:min(len(ranked), 100)], "rookies": rookies[:min(len(rookies), 24)]})
}

func (s *Server) getRace(c *gin.Context) {
	ctx := c.Request.Context()
	since, now, span := s.since(c, "24h")
	race, err := remember(s, "race "+span, 30*time.Second, func() ([]store.Runner, error) {
		if since == 0 {
			since = now - 365*day // All time is a year: the race has 96 points.
		}
		return s.store.Race(ctx, since, now, 5)
	})
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"cats": race})
}

func (s *Server) getGames(c *gin.Context) {
	ctx, now := c.Request.Context(), s.farm.Now()
	games, err := remember(s, "games", 30*time.Second, func() (games []store.GameStats, err error) {
		for _, kind := range []chain.Kind{chain.Roulette, chain.Hourly, chain.Daily, chain.Guess} {
			g, err := s.store.Game(ctx, kind.String(), now)
			if err != nil {
				return nil, err
			}
			info := s.farm.Game(kind)
			g.Edge, g.Price = float64(info.FeeBps)/10_000, int64(info.TicketPrice)
			switch kind {
			case chain.Roulette:
				g.Price = brain.MinBet
			case chain.Guess:
				g.Edge = 1 // 1 chance in 21 million: what it costs is what it loses.
			}
			games = append(games, g)
		}
		return games, nil
	})
	if err != nil {
		s.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, games)
}

// draft is settings ready to review.
type draft struct {
	Strategy brain.Strategy `json:"strategy"`
	Risk     string         `json:"risk"`
	About    string         `json:"about"`
	Notes    []string       `json:"notes"`
}

func newDraft(strategy brain.Strategy, notes []string) draft {
	return draft{strategy, strategy.Risk(), strategy.About(), notes}
}

func (s *Server) getPresets(c *gin.Context) {
	type preset struct {
		draft
		Name    string `json:"name"`
		Tagline string `json:"tagline"`
		Alive   string `json:"alive"`
		Profit  string `json:"profit"`
	}
	presets := []preset{}
	for _, p := range brain.Presets {
		presets = append(presets, preset{newDraft(p.Strategy, []string{}), p.Name, p.Tagline, p.Alive, p.Profit})
	}
	c.JSON(http.StatusOK, presets)
}

func (s *Server) getNames(c *gin.Context) {
	type name struct {
		Seed uint32 `json:"seed"`
		Name string `json:"name"`
	}
	names := []name{}
	for range number(c, "n", 6, 12) {
		seed := rand.Uint32()
		names = append(names, name{seed, brain.Name(seed)})
	}
	c.JSON(http.StatusOK, names)
}

// getLive passes on what happens on the farm, as server-sent events. A
// browser opens it again by itself when it drops.
func (s *Server) getLive(c *gin.Context) {
	if !s.limits.enter(c.ClientIP(), visitorTabs) {
		refuse(c, http.StatusTooManyRequests, "The farm is open in too many of your tabs. Close one.")
		return
	}
	defer s.limits.leave(c.ClientIP())
	events, stop := s.farm.Live.Listen()
	defer stop()
	if events == nil {
		refuse(c, http.StatusServiceUnavailable, "Too many people are watching right now.")
		return
	}
	header := c.Writer.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	fmt.Fprint(c.Writer, "retry: 5000\n\n")
	c.Writer.Flush()
	// Something every 15 seconds, or a proxy closes a quiet connection.
	ping := time.NewTicker(15 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case event, ok := <-events:
			if !ok { // It fell too far behind.
				return
			}
			fmt.Fprintf(c.Writer, "data: %s\n\n", event)
		case <-ping.C:
			fmt.Fprint(c.Writer, ": ping\n\n")
		}
		c.Writer.Flush()
	}
}

// text checks what an owner wrote.
func text(c *gin.Context, raw string, required bool) (string, bool) {
	raw = strings.TrimSpace(raw)
	if utf8.RuneCountInString(raw) > maxText || required && raw == "" {
		refuse(c, http.StatusBadRequest, fmt.Sprintf("Describe your cat in 1 to %d characters.", maxText))
		return "", false
	}
	return raw, true
}

func (s *Server) postStrategy(c *gin.Context) {
	var body struct {
		Text     *string         `json:"text"`
		Strategy *brain.Strategy `json:"strategy"`
	}
	if !read(c, &body) {
		return
	}
	if body.Text == nil {
		if body.Strategy == nil {
			refuse(c, http.StatusBadRequest, "Send a text or settings.")
			return
		}
		c.JSON(http.StatusOK, newDraft(brain.Limit(*body.Strategy)))
		return
	}
	owner := s.signedIn(c)
	if owner == "" {
		return
	}
	if s.writer == nil {
		refuse(c, http.StatusServiceUnavailable, "This farm cannot read texts. Set your cat up by hand.")
		return
	}
	words, ok := text(c, *body.Text, true)
	if !ok {
		return
	}
	if !s.limits.allow("text "+c.ClientIP(), day*time.Second/ownTexts, ownTexts) {
		refuse(c, http.StatusTooManyRequests, "Your network sent the texts the farm reads for it today. Set your cat up by hand.")
		return
	}
	ctx := c.Request.Context()
	taken, err := s.store.TakeText(ctx, owner, s.farm.Now(), ownTexts, allTexts)
	if err != nil {
		s.fail(c, err)
		return
	}
	if !taken {
		refuse(c, http.StatusTooManyRequests, "That was the last text the farm reads today. Set your cat up by hand.")
		return
	}
	strategy, notes, err := s.writer.Read(ctx, words)
	switch {
	case errors.Is(err, brain.ErrDeclined):
		refuse(c, http.StatusUnprocessableEntity, err.Error())
	case err != nil:
		s.log.Error("read a text", "err", err)
		refuse(c, http.StatusBadGateway, "Claude could not read it just now. Try again, or set your cat up by hand.")
	default:
		c.JSON(http.StatusOK, newDraft(strategy, notes))
	}
}

func (s *Server) postCat(c *gin.Context) {
	owner := s.signedIn(c)
	var body struct {
		Strategy     brain.Strategy `json:"strategy"`
		Seed         uint32         `json:"seed"`
		NameSeed     uint32         `json:"nameSeed"`
		Parent       int64          `json:"parent"`
		Instructions string         `json:"instructions"`
		Starter      bool           `json:"starter"`
	}
	if owner == "" || !read(c, &body) {
		return
	}
	instructions, ok := text(c, body.Instructions, false)
	if !ok {
		return
	}
	ctx, now := c.Request.Context(), s.farm.Now()
	if body.Parent != 0 {
		if _, err := s.store.Cat(ctx, body.Parent); errors.Is(err, store.ErrNotFound) {
			refuse(c, http.StatusBadRequest, "The cat to copy does not exist.")
			return
		} else if err != nil {
			s.fail(c, err)
			return
		}
	}
	recent, err := s.store.CountCats(ctx, owner, now-3_600)
	if err != nil {
		s.fail(c, err)
		return
	}
	if recent >= catsAnHour {
		refuse(c, http.StatusTooManyRequests, fmt.Sprintf("That is %d new cats in an hour. Let them settle in first.", recent))
		return
	}
	if body.Starter && !s.farm.CanGive() {
		refuse(c, http.StatusConflict, "The farm has no free chips to give right now. Create your cat without them, and send it devnet SOL.")
		return
	}
	if body.Starter && !s.limits.allow("starter "+c.ClientIP(), day*time.Second/visitorStarters, visitorStarters) {
		refuse(c, http.StatusConflict, "Your network took its free chips for today. Create your cat without them, and send it devnet SOL.")
		return
	}
	strategy, _ := brain.Limit(body.Strategy)
	cat, err := s.store.Create(ctx, store.NewCat{
		Owner: owner, Name: brain.Name(body.NameSeed), Seed: body.Seed, Strategy: strategy, Instructions: instructions, Parent: body.Parent,
		Starter: body.Starter, At: now, Address: s.farm.CatAddress, OwnerStarters: ownStarters, AllStarters: allStarters,
	})
	if errors.Is(err, store.ErrNoStarter) {
		refuse(c, http.StatusConflict, "No free chips are left for you today. Create your cat without them, and send it devnet SOL.")
		return
	} else if err != nil {
		s.fail(c, err)
		return
	}
	s.farm.Live.Cat(cat)
	c.JSON(http.StatusCreated, page(cat, owner))
}

// mine finds the cat a route names, if the visitor owns it.
func (s *Server) mine(c *gin.Context) (store.Cat, bool) {
	owner := s.signedIn(c)
	if owner == "" {
		return store.Cat{}, false
	}
	cat, ok := s.cat(c)
	if ok && cat.Owner != owner {
		refuse(c, http.StatusForbidden, "This cat is not yours.")
		return cat, false
	}
	if ok && (cat.Status == "retiring" || cat.Status == "retired") {
		refuse(c, http.StatusConflict, "This cat has retired.")
		return cat, false
	}
	return cat, ok
}

func (s *Server) patchCat(c *gin.Context) {
	cat, ok := s.mine(c)
	var body struct {
		Paused       *bool           `json:"paused"`
		Strategy     *brain.Strategy `json:"strategy"`
		Instructions *string         `json:"instructions"`
	}
	if !ok || !read(c, &body) {
		return
	}
	ctx, now := c.Request.Context(), s.farm.Now()
	strategy, instructions := cat.Strategy, cat.Instructions
	if body.Strategy != nil {
		strategy, _ = brain.Limit(*body.Strategy)
	}
	if body.Instructions != nil {
		if instructions, ok = text(c, *body.Instructions, false); !ok {
			return
		}
	}
	if body.Strategy != nil || body.Instructions != nil {
		game, at := strategy.Next(cat.ID, now)
		if err := s.store.SetStrategy(ctx, cat.ID, strategy, instructions, game, at); err != nil {
			s.fail(c, err)
			return
		}
	}
	if body.Paused != nil {
		from, to := "playing", "paused"
		if !*body.Paused {
			from, to = to, from
		}
		moved, err := s.store.Move(ctx, cat.ID, to, from)
		if err == nil && moved && to == "playing" {
			game, at := strategy.Next(cat.ID, now)
			err = s.store.Schedule(ctx, cat.ID, game, at)
		}
		if err != nil {
			s.fail(c, err)
			return
		}
		if !moved && cat.Status != to {
			refuse(c, http.StatusConflict, "Only a cat that is playing can be paused.")
			return
		}
	}
	s.answer(c, cat.ID)
}

func (s *Server) retireCat(c *gin.Context) {
	cat, ok := s.mine(c)
	if !ok {
		return
	}
	if _, err := s.store.Move(c.Request.Context(), cat.ID, "retiring", "new", "playing", "paused", "broke"); err != nil {
		s.fail(c, err)
		return
	}
	s.answer(c, cat.ID)
}

// answer sends a cat that changed, to its owner and everyone watching.
func (s *Server) answer(c *gin.Context, id int64) {
	cat, err := s.store.Cat(c.Request.Context(), id)
	if err != nil {
		s.fail(c, err)
		return
	}
	s.farm.Live.Cat(cat)
	c.JSON(http.StatusOK, page(cat, visitor(c)))
}

// static serves the site. A path that is not a file is one of its pages,
// which the app finds by itself.
func (s *Server) static(c *gin.Context) {
	if strings.HasPrefix(c.Request.URL.Path, "/api/") {
		refuse(c, http.StatusNotFound, "There is no such page.")
		return
	}
	if c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead {
		refuse(c, http.StatusMethodNotAllowed, "The site can only be read.")
		return
	}
	name := strings.TrimPrefix(path.Clean(c.Request.URL.Path), "/")
	if info, err := fs.Stat(s.opts.Site, name); err != nil || info.IsDir() {
		if path.Ext(name) != "" {
			c.Status(http.StatusNotFound)
			return
		}
		name = "200.html" // The app's shell, for every page.
	}
	header := c.Writer.Header()
	header.Set("Content-Security-Policy", s.csp)
	header.Set("X-Content-Type-Options", "nosniff")
	header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	header.Set("Cache-Control", "no-cache")
	if strings.HasPrefix(name, "_nuxt/") || strings.HasPrefix(name, "_fonts/") { // Their names change with their content.
		header.Set("Cache-Control", "public, max-age=31536000, immutable")
	}
	http.ServeFileFS(c.Writer, c.Request, s.opts.Site, name)
}

var inline = regexp.MustCompile(`(?s)<script([^>]*)>(.*?)</script>`)

// policy is the site's Content-Security-Policy: its own files, and the
// scripts written into its pages, by their hashes.
func policy(site fs.FS) (string, error) {
	hashes := []string{"'self'"}
	pages, err := fs.Glob(site, "*.html")
	if err != nil {
		return "", err
	}
	for _, name := range pages {
		html, err := fs.ReadFile(site, name)
		if err != nil {
			return "", err
		}
		for _, script := range inline.FindAllSubmatch(html, -1) {
			if !strings.Contains(string(script[1]), "src=") && len(script[2]) > 0 {
				sum := sha256.Sum256(script[2])
				hashes = append(hashes, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
			}
		}
	}
	slices.Sort(hashes[1:])
	return "default-src 'self'; script-src " + strings.Join(slices.Compact(hashes), " ") +
		"; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; worker-src 'self' blob:" +
		"; frame-ancestors 'none'; object-src 'none'; base-uri 'none'; form-action 'self'", nil
}
