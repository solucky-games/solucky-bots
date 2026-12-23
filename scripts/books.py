"""Checks each cat's chips in the farm's books against its purse on the chain.

python3 scripts/books.py <farm.db> [rpc] [program]   (devnet by default; exits 1 on a mismatch)
On the chain a bet's chips leave at once; the books count them when it settles, so open stakes come off first.
"""
import base64, json, sqlite3, sys, urllib.request

db = sys.argv[1]
rpc = sys.argv[2] if len(sys.argv) > 2 else "https://api.devnet.solana.com"
program = sys.argv[3] if len(sys.argv) > 3 else "6yv7B7w4qEtTJXDtto2U3mYaCgZ1QxEsBZsBn9wFYnqW"


def purse(owner):
    body = {"jsonrpc": "2.0", "id": 1, "method": "getProgramAccounts", "params": [program, {
        "encoding": "base64", "commitment": "confirmed",
        "filters": [{"dataSize": 97}, {"memcmp": {"offset": 8, "bytes": owner}}]}]}
    request = urllib.request.Request(rpc, json.dumps(body).encode(), {"Content-Type": "application/json"})
    accounts = json.load(urllib.request.urlopen(request, timeout=30))["result"]
    data = [base64.b64decode(a["account"]["data"][0]) for a in accounts]
    return len(data), sum(int.from_bytes(d[80:88], "little") + int.from_bytes(d[88:96], "little") for d in data)


books = sqlite3.connect(f"file:{db}?mode=ro", uri=True)
cats = books.execute("""
    SELECT c.id, c.address, c.status, c.chips,
      (SELECT coalesce(sum(stake), 0) FROM plays WHERE cat_id = c.id AND status IN ('open', 'sending')),
      (SELECT count(*) FROM plays WHERE cat_id = c.id AND status IN ('open', 'sending')),
      (SELECT count(*) FROM transfers WHERE cat_id = c.id AND status = 'sending')
    FROM cats c WHERE c.address IS NOT NULL ORDER BY c.id""").fetchall()
bad = 0
for id, address, status, chips, open_stake, open_plays, sending in cats:
    found, onchain = purse(address)
    expected = chips - open_stake
    verdict = "ok" if onchain == expected else "busy" if sending else "MISMATCH"
    bad += verdict == "MISMATCH"
    print(f"cat {id:>3} {status:<8} books {chips:>5} - open {open_stake:>4} ({open_plays} plays) = {expected:>5}"
          f"  chain {onchain:>5} ({found} purse)  {verdict}")
print(f"{len(cats)} cats, {bad} mismatched")
sys.exit(1 if bad else 0)
