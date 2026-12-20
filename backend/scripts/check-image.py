"""Smoke test the production image published to a local port by Compose."""

import json
import re
import secrets
import sys
from http.client import HTTPConnection


def fetch(path, status, media, method="GET"):
    conn = HTTPConnection("127.0.0.1", port, timeout=10)
    try:
        conn.request(method, path)
        response = conn.getresponse()
        body = response.read()
        if (response.status != status or not response.getheader("X-Request-ID")
                or response.headers.get_content_type() != media or not body):
            raise RuntimeError(f"expected {status} {media}, got {response.status}")
        return response.headers, body
    finally:
        conn.close()


port = int(sys.argv[1])
for probe in ("healthz", "readyz"):
    if json.loads(fetch("/api/v1/" + probe, 200, "application/json")[1]) != {"status": "ok"}:
        raise RuntimeError("invalid probe response")
fetch("/auth/dev-login", 404, "application/json", "POST")
fetch("/api/v1/me", 401, "application/json")
fetch("/mockServiceWorker.js", 404, "application/json")
_, index = fetch("/", 200, "text/html")
headers, shared = fetch("/s/" + secrets.token_urlsafe(32), 200, "text/html")
if shared != index or b'id="root"' not in index:
    raise RuntimeError("missing SPA fallback")
for key, expected in (("X-Robots-Tag", "noindex"), ("Cache-Control", "no-store"),
                      ("Referrer-Policy", "no-referrer")):
    if headers.get(key) != expected:
        raise RuntimeError("missing share policy " + key)

types = {"js": "text/javascript", "css": "text/css"}
found = set()
for asset, ext in re.findall(r'(?:src|href)="(/assets/[^"]+\.(js|css))"', index.decode()):
    _, data = fetch(asset, 200, types[ext])
    if b"mockServiceWorker.js" in data or b"/auth/dev-login" in data:
        raise RuntimeError("development code in the entry bundle")
    print(asset, len(data), "bytes")
    found.add(ext)
if found != set(types):
    raise RuntimeError("entry script or stylesheet missing")
print("PASS readiness, production routes, SPA, share headers and entry assets")
