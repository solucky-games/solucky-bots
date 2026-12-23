-- Times are Unix seconds and amounts whole chips, unless they say lamports.

CREATE TABLE IF NOT EXISTS cats (
  id            INTEGER PRIMARY KEY AUTOINCREMENT, -- its wallet comes from this and the farm's secret
  address       TEXT UNIQUE,
  owner         TEXT NOT NULL,                     -- a wallet: the farm's own for its house cats
  house         INTEGER NOT NULL,
  name          TEXT NOT NULL,
  seed          INTEGER NOT NULL,                  -- what it looks like
  risk          TEXT NOT NULL,
  about         TEXT NOT NULL,                     -- public, written from the settings
  strategy      TEXT NOT NULL,                     -- JSON
  instructions  TEXT NOT NULL,                     -- what its owner wrote: only its owner sees it
  parent        INTEGER REFERENCES cats(id),
  starter       INTEGER NOT NULL,                  -- 1: the farm gives it its first chips
  status        TEXT NOT NULL DEFAULT 'new' CHECK (status IN ('new', 'playing', 'paused', 'broke', 'retiring', 'retired')),
  resting_until INTEGER NOT NULL DEFAULT 0,
  next_game     TEXT NOT NULL DEFAULT '',
  next_at       INTEGER NOT NULL DEFAULT 0,
  lamports      INTEGER NOT NULL DEFAULT 0,        -- in its wallet, when last seen
  -- Kept in step with plays and transfers: chips = put - staked + won, of settled plays.
  chips         INTEGER NOT NULL DEFAULT 0,
  put           INTEGER NOT NULL DEFAULT 0,
  plays         INTEGER NOT NULL DEFAULT 0,
  wins          INTEGER NOT NULL DEFAULT 0,
  staked        INTEGER NOT NULL DEFAULT 0,
  won           INTEGER NOT NULL DEFAULT 0,
  best          INTEGER NOT NULL DEFAULT 0,
  created_at    INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS cats_owner ON cats (owner);
CREATE INDEX IF NOT EXISTS cats_parent ON cats (parent) WHERE parent IS NOT NULL;
CREATE INDEX IF NOT EXISTS cats_due ON cats (next_at) WHERE status = 'playing';

CREATE TABLE IF NOT EXISTS plays (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  cat_id     INTEGER NOT NULL REFERENCES cats(id),
  game       TEXT NOT NULL,
  period     INTEGER NOT NULL,                     -- its round
  bet        TEXT NOT NULL,                        -- in words
  numbers    TEXT NOT NULL,                        -- JSON
  stake      INTEGER NOT NULL,
  edge       REAL NOT NULL,                        -- the chips the house keeps of it on average
  status     TEXT NOT NULL CHECK (status IN ('sending', 'open', 'won', 'lost', 'failed')),
  payout     INTEGER NOT NULL DEFAULT 0,
  drawn      INTEGER NOT NULL DEFAULT -1,
  at         INTEGER NOT NULL,
  settled_at INTEGER NOT NULL DEFAULT 0,
  signature  TEXT NOT NULL,
  last_valid INTEGER NOT NULL                      -- the last block height it can land at
);
-- SQLite only uses a partial index for a query that repeats its condition word for word.
DROP INDEX IF EXISTS plays_cat; -- plays_cat_settled covers it.
CREATE INDEX IF NOT EXISTS plays_cat_settled ON plays (cat_id, settled_at);
CREATE INDEX IF NOT EXISTS plays_pending ON plays (status, game, period) WHERE settled_at = 0;
CREATE INDEX IF NOT EXISTS plays_settled ON plays (settled_at, cat_id, game, stake, payout) WHERE settled_at > 0;
-- The program adds a second bet to the first, and pays both as one.
CREATE UNIQUE INDEX IF NOT EXISTS plays_one_bet_a_minute ON plays (cat_id, period) WHERE game = 'roulette' AND status <> 'failed';

-- Chips that came into a cat or left it other than by playing.
CREATE TABLE IF NOT EXISTS transfers (
  id         INTEGER PRIMARY KEY AUTOINCREMENT,
  cat_id     INTEGER NOT NULL REFERENCES cats(id),
  kind       TEXT NOT NULL CHECK (kind IN ('starter', 'top-up', 'sold', 'fix')),
  chips      INTEGER NOT NULL,                     -- negative when they left
  lamports   INTEGER NOT NULL,                     -- what they cost or fetched; a starter's is all the farm sent
  status     TEXT NOT NULL CHECK (status IN ('sending', 'done', 'failed')),
  signature  TEXT NOT NULL,
  last_valid INTEGER NOT NULL,
  at         INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS transfers_cat ON transfers (cat_id, at);

-- Rounds the cats played, for the farm to draw, pay and tidy up.
CREATE TABLE IF NOT EXISTS rounds (
  game   TEXT NOT NULL,
  period INTEGER NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('open', 'settled', 'pruned')),
  drawn  INTEGER NOT NULL DEFAULT -1,
  PRIMARY KEY (game, period)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS rounds_status ON rounds (status, game, period);

CREATE TABLE IF NOT EXISTS sessions (
  token      BLOB PRIMARY KEY,                     -- the SHA-256 of the cookie
  address    TEXT NOT NULL,
  expires_at INTEGER NOT NULL
) WITHOUT ROWID;

-- Texts sent to Claude, to keep to the daily limits.
CREATE TABLE IF NOT EXISTS texts (
  address TEXT NOT NULL,
  at      INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS texts_at ON texts (at);
