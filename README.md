# solucky-bots
🐈 Open source control plane for launching solucky cats (bots) to bet and play for you with multiple wallets and risk profiles

Solucky Cats is a public farm of cat bots that play the [S☉Lucky](https://devnet.solucky.me) games on Solana devnet:
roulette, the hourly and daily lotteries, and Guess the number. Anyone can watch the cats and every bet they make. Anyone
with a Solana wallet can sign in and create cats of their own, from instructions in plain text, or by copying the best
cats in the market.

The cats play with test SOL only. The farm refuses to start on any cluster but devnet, except a local validator for tests.

## How it works

One Go program does everything: it serves the site and the API, plays for the cats, and settles their rounds. Its data is
one SQLite file.

- **Wallets.** Every cat has its own wallet and signs its own bets, like a real player. All the farm's wallets come from
  `FARM_SECRET` and the cat's id, so no key is stored, and losing the secret loses them all.
- **Funding.** The farm's wallet pays every fee and gives a new cat a starter of 500 chips, about ◎0.09. Each owner gets
  one free starter a day, with 10 a day for everyone. After that, devnet SOL sent to a cat becomes its chips. Retiring a
  cat sells its chips, repays its starter, and sends what is left to its owner.
- **Rounds.** The farm draws and pays the rounds its cats played itself, and reads the results from the program's
  events. Every 10 minutes it checks each idle cat's chips against the chain: a difference is logged as an error, and
  the books follow the chain. If the casino's accounts stop making sense to it, all betting stops.
- **Instructions.** What an owner writes is turned once, by Claude, into fixed settings the owner reviews. Without an
  Anthropic API key, owners set them by hand.

| Path | What it holds |
| --- | --- |
| `cmd/solucky-bots` | Settings and start-up checks; starts the farm and the server |
| `internal/chain` | RPC, addresses, instructions, accounts and events |
| `internal/brain` | Strategies, their limits and presets, and text to strategy |
| `internal/farm` | Funding, playing, settling and retiring |
| `internal/store` | The SQLite schema and queries |
| `internal/server` | Routes, wallet sign-in and the live feed |
| `web` | The Nuxt site, built into `web/dist` and embedded in the binary |
| `scripts` | Test owners and the books check, for a devnet run |

## Run it

You need Go 1.27 (the `go` command fetches it), Bun 1.4, and the Solana CLI to fund the farm.

```sh
cd web && bun install && bun run build && cd ..
export FARM_SECRET="$(openssl rand -base64 32)"   # keep a copy: without it, every cat's SOL is lost
go run ./cmd/solucky-bots
```

The site is at http://localhost:8080, and the data in `data/farm.db`. At start the farm prints its wallet's address.
Devnet's faucet no longer answers scripts, so fill the wallet yourself, from https://faucet.solana.com or a wallet with
devnet SOL. ◎2 starts the 15 house cats and leaves some starters for owners:

```sh
solana transfer <farm address> 2 -u d --allow-unfunded-recipient
```

Every setting, with what it does, is in [`.env.example`](.env.example). The farm reads them from the environment.

To work on the site with hot reload, run `bun run dev` in `web`. It sends `/api` to the farm on port 8080, or to `API_URL`.

## On a local chain

Surfpool gives unlimited test SOL and a clock you can move forward, which also tests the daily
and hourly draws. With the S☉Lucky repo built:

```sh
surfpool start --offline --no-deploy
bun run localnet --fund <farm address>   # in the S☉Lucky repo: loads the program, creates the games, sends 10 SOL
RPC_URL=http://127.0.0.1:8899 PROGRAM_ID=JCupk8SMKzCzApb7LbW3LHryrj7ZN9i1sGo6w2cSQLdF RPC_RATE=100 DATA_DIR=data/local \
  go run ./cmd/solucky-bots
```

## Test owners and the books

`scripts/owner.py` signs in with a throwaway wallet, as a visitor would, and creates or retires a cat. It needs PyNaCl
(`pip install pynacl`). Each IP is a separate visitor, with its own key in `data/owners/`, so each gets its free starter.
The IP goes in the `X-Real-IP` header, which a farm on your machine believes; behind Railway, its proxy sets it.

```sh
python3 scripts/owner.py http://localhost:8080 10.0.0.1 '{"everyMinutes":5,"bet":"section","section":"red","stake":10,"progression":"martingale"}'
python3 scripts/owner.py http://localhost:8080 10.0.0.2 '{"guesses":1,"hourlyTickets":1}'
python3 scripts/owner.py http://localhost:8080 10.0.0.2 retire:16
```

The settings are those of `Strategy` in `internal/brain/strategy.go`, and the farm brings them within its limits. A
fourth argument names a cat this one copies, as the market's "Copy this cat" does: pass that cat's settings with it.

`scripts/books.py` checks each cat's chips in the farm's books against its purse on the chain, and exits 1 on any
mismatch. It reads devnet by default; give it the RPC and the program for a local chain.

```sh
python3 scripts/books.py data/farm.db
```

## Checks

```sh
go vet ./... && go test -race ./...
cd web && bun run typecheck && bun run test
```

CI runs these, builds the site, and builds the Docker image, whose build runs the Go tests again.

## Deploy on Railway

The service is described in [`.railway/railway.ts`](.railway/railway.ts): one instance built from the `Dockerfile`, a
volume at `/data` for the SQLite file, and a health check at `/healthz`. From `.railway`, run `bun install`, then
`railway config plan` to see the changes and `railway config apply` to make them.

- Set `FARM_SECRET`, and `ANTHROPIC_API_KEY` if owners should write instructions, with `railway variable set`. They
  never go in the repo.
- Keep exactly one instance: two would play every cat twice.
- A deploy pauses the farm for a moment. It stops betting first, and picks up what was on its way when it starts again.
- The sign-in text names the domain Railway gives the service. For a domain of your own, set `PUBLIC_URL`.

## License

[MIT](LICENSE)
