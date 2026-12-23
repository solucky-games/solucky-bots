// Command solucky-bots runs the cat farm: its site, its API, and the cats.
// Every setting is an environment variable; .env.example lists them.
package main

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/gagliardetto/solana-go"

	"github.com/solucky-games/solucky-bots/internal/brain"
	"github.com/solucky-games/solucky-bots/internal/chain"
	"github.com/solucky-games/solucky-bots/internal/farm"
	"github.com/solucky-games/solucky-bots/internal/server"
	"github.com/solucky-games/solucky-bots/internal/store"
	"github.com/solucky-games/solucky-bots/web"
)

// devnetProgram is the casino on devnet.
const devnetProgram = "6yv7B7w4qEtTJXDtto2U3mYaCgZ1QxEsBZsBn9wFYnqW"

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("the farm stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	secret := os.Getenv("FARM_SECRET")
	if len(secret) < 32 {
		return errors.New("FARM_SECRET must be at least 32 characters: every wallet of the farm comes from it")
	}
	rpc := cmp.Or(os.Getenv("RPC_URL"), "https://api.devnet.solana.com")
	program, err := solana.PublicKeyFromBase58(cmp.Or(os.Getenv("PROGRAM_ID"), devnetProgram))
	if err != nil {
		return errors.New("PROGRAM_ID is not an address")
	}
	rate, err := strconv.ParseFloat(cmp.Or(os.Getenv("RPC_RATE"), "9"), 64)
	if err != nil || rate <= 0 {
		return errors.New("RPC_RATE is requests a second, such as 9")
	}
	houseCats, err := strconv.Atoi(cmp.Or(os.Getenv("HOUSE_CATS"), "15"))
	if err != nil || houseCats < 0 {
		return errors.New("HOUSE_CATS is a number of cats, such as 15")
	}
	data := cmp.Or(os.Getenv("DATA_DIR"), "data")
	if err := os.MkdirAll(data, 0o700); err != nil {
		return err
	}
	db, err := store.Open(filepath.Join(data, "farm.db"))
	if err != nil {
		return err
	}
	defer db.Close()

	client, err := chain.Dial(ctx, rpc, program, rate)
	if err != nil {
		return err
	}
	f := farm.New(db, client, []byte(secret), log)
	log.Info("the farm's wallet pays every fee and every starter: fill it with devnet SOL", "address", f.Address(), "cluster", client.Cluster)
	writer, err := brain.NewWriter(ctx)
	if err != nil {
		log.Warn("texts cannot become strategies: settings are made by hand", "err", err)
	}
	srv, err := server.New(db, f, writer, server.Options{
		Cluster: client.Cluster, Casino: cmp.Or(os.Getenv("CASINO_URL"), "https://devnet.solucky.me"), PublicURL: publicURL(), Site: web.Site,
		Railway: os.Getenv("RAILWAY_ENVIRONMENT_ID") != "",
	}, log)
	if err != nil {
		return err
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		f.Run(ctx, houseCats)
	}()
	site := &http.Server{
		Addr:              ":" + cmp.Or(os.Getenv("PORT"), "8080"),
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		// Requests end with the farm, the live feed's too.
		BaseContext: func(net.Listener) context.Context { return ctx },
		ErrorLog:    slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		site.Shutdown(shutdown)
	}()
	log.Info("the site is open", "address", site.Addr)
	if err := site.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		stop()
		<-done
		return err
	}
	<-done // The cats finish what they were doing.
	log.Info("the farm closed")
	return nil
}

// publicURL is the site's address, for the text a wallet signs to sign in.
// Without one, sign-in trusts the request's Host, which only a proxy that
// checks it makes safe: Railway names the domain it gave the service.
func publicURL() string {
	if domain := os.Getenv("RAILWAY_PUBLIC_DOMAIN"); domain != "" {
		return cmp.Or(os.Getenv("PUBLIC_URL"), "https://"+domain)
	}
	return os.Getenv("PUBLIC_URL")
}
