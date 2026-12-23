"""A test owner: signs in with a throwaway wallet and creates or retires one cat, as a visitor would.

python3 scripts/owner.py <site> <ip> '<strategy json>' [parent]
python3 scripts/owner.py <site> <ip> retire:<cat id>

Each ip is one visitor, sent as X-Real-IP, with its key in the git-ignored data/owners/<ip>.key.
"""
import base64, json, os, sys, urllib.request
from http.cookiejar import CookieJar
from nacl.signing import SigningKey

ALPHABET = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"


def b58(data: bytes) -> str:
    n, out = int.from_bytes(data, "big"), ""
    while n:
        n, r = divmod(n, 58)
        out = ALPHABET[r] + out
    return "1" * (len(data) - len(data.lstrip(b"\0"))) + out


site, ip = sys.argv[1], sys.argv[2]
strategy = sys.argv[3] if sys.argv[3].startswith("retire:") else json.loads(sys.argv[3])
parent = int(sys.argv[4]) if len(sys.argv) > 4 else 0
keys = os.path.join(os.path.dirname(os.path.abspath(__file__)), "..", "data", "owners")
os.makedirs(keys, 0o700, exist_ok=True)
path = os.path.join(keys, f"{ip}.key")
if not os.path.exists(path):
    with open(os.open(path, os.O_WRONLY | os.O_CREAT, 0o600), "wb") as f:
        f.write(bytes(SigningKey.generate()))
key = SigningKey(open(path, "rb").read())
address = b58(bytes(key.verify_key))
web = urllib.request.build_opener(urllib.request.HTTPCookieProcessor(CookieJar()))


def call(method, route, body=None):
    request = urllib.request.Request(site + route, method=method, data=json.dumps(body).encode() if body else None,
                                     headers={"Content-Type": "application/json", "X-Real-IP": ip})
    try:
        with web.open(request) as response:
            return response.status, json.loads(response.read() or b"null")
    except urllib.error.HTTPError as e:
        return e.code, json.loads(e.read() or b"null")


_, nonce = call("POST", "/api/session/nonce", {"address": address})
signature = base64.b64encode(key.sign(nonce["message"].encode()).signature).decode()
status, session = call("POST", "/api/session", {"address": address, "signature": signature})
assert status == 200 and session["address"] == address, (status, session)
if isinstance(strategy, str) and strategy.startswith("retire:"):
    status, cat = call("POST", f"/api/cats/{strategy[7:]}/retire")
    print(status, address, cat.get("id"), cat.get("status"), cat.get("error") or "", sep="  ")
    sys.exit()
status, cat = call("POST", "/api/cats", {"strategy": strategy, "seed": int.from_bytes(os.urandom(4), "big"),
                                          "nameSeed": int.from_bytes(os.urandom(4), "big"), "parent": parent,
                                          "starter": session["starter"], "instructions": ""})
print(status, address, cat.get("id"), cat.get("name"), cat.get("risk"), cat.get("error") or "", sep="  ")
