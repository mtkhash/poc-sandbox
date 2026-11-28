# day68 ステップ3: 手元の署名の鍵（compose の既定値）で、期限切れなど作りにくいトークンを作る。
#   python3 step3-sign.py '<claims の JSON>'   → JWT（header は ES256・kid・typ at+jwt）
import base64, hashlib, json, sys
from cryptography.hazmat.primitives.serialization import load_der_private_key
from cryptography.hazmat.primitives.asymmetric import ec
from cryptography.hazmat.primitives import hashes
from cryptography.hazmat.primitives.asymmetric.utils import decode_dss_signature

KEY = "MIGHAgEAMBMGByqGSM49AgEGCCqGSM49AwEHBG0wawIBAQQgJeYMlbbKEvXKbqW8KQXXnlrMaVI9r+6gkO0ZCRAZlGOhRANCAAR9NUPxyZwBGf11V1WW6PDSUNMNA17FvquVz6J0k0n+zZfPzfkYNlltJyUK/ZUX5HrhI6XH12J4cHqAhNMGTSme"
b64 = lambda b: base64.urlsafe_b64encode(b).rstrip(b"=").decode()
k = load_der_private_key(base64.b64decode(KEY), None)
n = k.public_key().public_numbers()
jwk = {"crv": "P-256", "kty": "EC", "x": b64(n.x.to_bytes(32, "big")), "y": b64(n.y.to_bytes(32, "big"))}
kid = b64(hashlib.sha256(json.dumps(jwk, separators=(",", ":"), sort_keys=True).encode()).digest())
h = {"alg": "ES256", "kid": kid, "typ": "at+jwt"}
si = b64(json.dumps(h).encode()) + "." + b64(sys.argv[1].encode())
r, s = decode_dss_signature(k.sign(si.encode(), ec.ECDSA(hashes.SHA256())))
print(si + "." + b64(r.to_bytes(32, "big") + s.to_bytes(32, "big")))
