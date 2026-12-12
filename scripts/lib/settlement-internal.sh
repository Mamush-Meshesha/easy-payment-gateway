# settlement_internal METHOD PATH [JSON]: calls settlement-service's internal
# API and prints the body, then the HTTP status on the last line.
# That API takes only admin-service's client certificate, so the call is made
# from inside the admin-service container. Source this file; do not run it.
settlement_internal() {
  local root; root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
  docker compose -f "$root/docker-compose.yml" exec -T -e M="$1" -e P="$2" -e B="${3:-}" admin-service node -e '
    const fs = require("fs"), https = require("https"), e = process.env;
    const req = https.request(`https://settlement-service:${e.SETTLEMENT_INTERNAL_PORT || 3443}/internal/settlements${e.P}`, {
      method: e.M, headers: { "Content-Type": "application/json", "Content-Length": Buffer.byteLength(e.B) },
      ca: fs.readFileSync(e.MTLS_CA_CERT), cert: fs.readFileSync(e.MTLS_SERVER_CERT), key: fs.readFileSync(e.MTLS_SERVER_KEY),
    }, (r) => { let d = ""; r.on("data", (c) => (d += c)); r.on("end", () => console.log(`${d}\n${r.statusCode}`)); });
    req.on("error", (x) => { console.log(`${JSON.stringify({ error: x.message })}\n000`); });
    req.end(e.B);' 2>/dev/null
}
