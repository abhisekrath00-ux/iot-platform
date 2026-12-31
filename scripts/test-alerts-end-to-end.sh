#!/usr/bin/env bash
# Disposable Ubuntu Actions runner only. Proves the alert path end to end on a real
# stack: a telemetry reading breaches a rule, the ingest worker raises an alert, and
# the alert reaches a webhook receiver and an SMTP sink. No real accounts, no live
# activation: both destinations are sinks this script starts and reads back.
set -euo pipefail
[ "${GITHUB_ACTIONS:-}" = true ] && [ "${RUNNER_OS:-}" = Linux ] || { echo 'Only run on a disposable Ubuntu Actions runner'; exit 1; }
[ "$(id -u)" = 0 ] || { echo 'Run with sudo'; exit 1; }

root=$(cd "$(dirname "$0")/.." && pwd)
work=$(mktemp -d)
priv=$(hostname -I | awk '{print $1}')
export DATABASE_URL='postgres://postgres:alerts-ci@127.0.0.1:5432/hexthings?sslmode=disable'

cleanup() {
  pkill -x ingest 2>/dev/null || true
  pkill -x api 2>/dev/null || true
  pkill -f "alerts-sink" 2>/dev/null || true
  pkill -x mosquitto 2>/dev/null || true
  pg_ctlcluster "$(ls /etc/postgresql | head -1)" main stop 2>/dev/null || true
}
trap cleanup EXIT

echo '--- dependencies'
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq
apt-get install -y -qq postgresql mosquitto mosquitto-clients curl jq python3 >/dev/null

echo '--- database'
pg_ctlcluster "$(ls /etc/postgresql | head -1)" main start
su postgres -c "psql -q -c \"ALTER USER postgres PASSWORD 'alerts-ci'\""
su postgres -c "psql -q -c 'CREATE DATABASE hexthings'"
pg_isready -h 127.0.0.1

echo '--- broker'
printf 'listener 1883 127.0.0.1\nallow_anonymous true\npersistence false\n' > /etc/mosquitto/mosquitto.conf
mkdir -p /run/mosquitto && chown mosquitto /run/mosquitto
pkill -x mosquitto || true
for _ in $(seq 1 10); do pgrep -x mosquitto >/dev/null || break; sleep 1; done
setsid nohup mosquitto -c /etc/mosquitto/mosquitto.conf >"$work/mosquitto.log" 2>&1 &
for _ in $(seq 1 10); do ss -ltn | grep -q '127.0.0.1:1883' && break; sleep 1; done
ss -ltn | grep -q '127.0.0.1:1883' || { cat "$work/mosquitto.log"; exit 1; }

echo '--- build'
( cd "$root/server"
  go build -trimpath -o "$work/api" ./cmd/api
  go build -trimpath -o "$work/ingest" ./cmd/ingest
  go build -trimpath -o "$work/tenantctl" ./cmd/tenantctl )
ls -l "$work/api" "$work/ingest" "$work/tenantctl"

echo '--- sinks'
cat > "$work/webhook-sink.py" <<'PY'
import http.server, sys
out = sys.argv[1]
class H(http.server.BaseHTTPRequestHandler):
    def do_POST(self):
        n = int(self.headers.get('Content-Length', 0))
        body = self.rfile.read(n)
        with open(out, 'ab') as f:
            f.write(b'--- request\n')
            f.write(('path: ' + self.path + '\n').encode())
            for k, v in self.headers.items():
                f.write((k + ': ' + v + '\n').encode())
            f.write(b'\n' + body + b'\n')
        self.send_response(200)
        self.send_header('Content-Length', '2')
        self.end_headers()
        self.wfile.write(b'ok')
    def log_message(self, *a):
        pass
http.server.HTTPServer(('0.0.0.0', 9099), H).serve_forever()
PY
cat > "$work/smtp-sink.py" <<'PY'
import socket, sys, threading
out = sys.argv[1]
def handle(c):
    f = c.makefile('rwb')
    def send(line):
        f.write((line + '\r\n').encode()); f.flush()
    send('220 alerts-sink ESMTP')
    data_mode = False
    while True:
        line = f.readline()
        if not line:
            break
        text = line.decode(errors='replace').rstrip('\r\n')
        if data_mode:
            if text == '.':
                data_mode = False
                send('250 queued')
                continue
            with open(out, 'a') as o:
                o.write(text + '\n')
            continue
        verb = text.split(' ')[0].upper()
        if verb in ('EHLO', 'HELO'):
            send('250-alerts-sink')
            send('250 SIZE 10240000')
        elif verb == 'MAIL':
            send('250 sender ok')
        elif verb == 'RCPT':
            send('250 recipient ok')
        elif verb == 'DATA':
            data_mode = True
            send('354 go ahead')
        elif verb == 'QUIT':
            send('221 bye')
            break
        else:
            send('250 ok')
    c.close()
s = socket.socket()
s.setsockopt(socket.SOL_SOCKET, socket.SO_REUSEADDR, 1)
s.bind(('0.0.0.0', 2525))
s.listen(8)
while True:
    c, _ = s.accept()
    threading.Thread(target=handle, args=(c,), daemon=True).start()
PY
setsid nohup python3 "$work/webhook-sink.py" "$work/hook.txt" >"$work/webhook-sink.log" 2>&1 &
setsid nohup python3 "$work/smtp-sink.py" "$work/mail.txt" >"$work/smtp-sink.log" 2>&1 &
for _ in $(seq 1 10); do ss -ltn | grep -q ':9099' && ss -ltn | grep -q ':2525' && break; sleep 1; done
ss -ltn | grep -q ':9099' || { cat "$work/webhook-sink.log"; exit 1; }
ss -ltn | grep -q ':2525' || { cat "$work/smtp-sink.log"; exit 1; }
echo "webhook sink on $priv:9099, SMTP sink on $priv:2525"

echo '--- control plane'
export MQTT_HOST=127.0.0.1 MQTT_PORT=1883 MQTT_TLS=false
export API_PORT=8000 JWT_SIGNING_SECRET='ci-alerts-secret-not-a-deployment' LOCAL_LOGIN=1
export MIGRATIONS_DIR="$root/server/migrations"
( cd "$work" && setsid nohup ./api >"$work/api.log" 2>&1 & )
for _ in $(seq 1 60); do curl -fsS http://127.0.0.1:8000/readyz >/dev/null 2>&1 && break; sleep 1; done
curl -fsS http://127.0.0.1:8000/readyz || { tail -30 "$work/api.log"; exit 1; }

"$work/tenantctl" create --id ci-alerts --name 'CI alerts' --admin-email ci-alerts@example.invalid --password-stdin <<'PW'
Ci-Alerts-Pass-2026!
PW
TOKEN=$(curl -fsS -X POST http://127.0.0.1:8000/auth/login -H 'Content-Type: application/json' \
  -d '{"email":"ci-alerts@example.invalid","password":"Ci-Alerts-Pass-2026!"}' | jq -r .token)
api() { curl -fsS -H "Authorization: Bearer $TOKEN" -H 'Content-Type: application/json' "$@"; }

# A gateway row so the reading has an owner; the product's own mint path creates it.
api -X POST http://127.0.0.1:8000/v1/enrollment/tokens \
  -d '{"site_id":"ci-alerts-main","serial":"CI-ALERTS-0001","kind":"edge","ttl_hours":1}' > "$work/claim.json"
GW=$(jq -r .gateway_id "$work/claim.json")
echo "gateway $GW"
if [ "$(su postgres -c "psql -d hexthings -tAc \"select count(*) from gateways where id='$GW'\"")" = 0 ]; then
  su postgres -c "psql -d hexthings -q -c \"INSERT INTO gateways(id,tenant_id,site_id,serial,status) VALUES('$GW','ci-alerts','ci-alerts-main','CI-ALERTS-0001','active')\""
  echo 'gateway row created for the test (the mint path does not create one)'
fi

echo '--- channels'
HOOK=$(api -X POST http://127.0.0.1:8000/v1/notifications/channels -d "{\"type\":\"webhook\",\"target\":\"http://$priv:9099/hook\"}")
HOOK_ID=$(echo "$HOOK" | jq -r .id)
MAIL=$(api -X POST http://127.0.0.1:8000/v1/notifications/channels -d '{"type":"email","target":"sink@example.invalid"}')
MAIL_ID=$(echo "$MAIL" | jq -r .id)
echo "webhook channel $HOOK_ID, email channel $MAIL_ID"
api -X PATCH "http://127.0.0.1:8000/v1/notifications/channels/$HOOK_ID" -d '{"enabled":true}' >/dev/null
api -X PATCH "http://127.0.0.1:8000/v1/notifications/channels/$MAIL_ID" -d '{"enabled":true}' >/dev/null

echo '--- rule'
api -X POST http://127.0.0.1:8000/v1/rules \
  -d '{"name":"Power over 100 W","enabled":true,"definition":{"point_id":"watts","op":">","threshold":100,"severity":"critical","message":"Power over 100 W"}}' > "$work/rule.json"
jq -c '{id,name,enabled}' "$work/rule.json"

echo '--- ingest worker'
export SMTP_HOST=127.0.0.1 SMTP_PORT=2525 ALERT_FROM_EMAIL=alerts@example.invalid
( cd "$work" && setsid nohup ./ingest >"$work/ingest.log" 2>&1 & )
sleep 4
tail -3 "$work/ingest.log"

echo '--- a reading that breaches the rule'
EVENT=$(python3 -c 'import uuid;print(uuid.uuid4())')
NOW=$(date -u +%Y-%m-%dT%H:%M:%SZ)
mosquitto_pub -h 127.0.0.1 -t "t/ci-alerts/g/$GW/telemetry" -m "{\"event_id\":\"$EVENT\",\"tenant_id\":\"ci-alerts\",\"gateway_id\":\"$GW\",\"device_id\":\"meter-1\",\"point_id\":\"watts\",\"observed_at\":\"$NOW\",\"value\":250,\"unit\":\"W\",\"quality\":\"measured\",\"schema_version\":1}"

for _ in $(seq 1 30); do
  n=$(api http://127.0.0.1:8000/v1/alerts | jq 'length' 2>/dev/null || echo 0)
  [ "$n" -gt 0 ] && break
  sleep 1
done
# Delivery runs after the alert row is written, so give the senders their own window.
for _ in $(seq 1 20); do
  [ -s "$work/hook.txt" ] && [ -s "$work/mail.txt" ] && break
  sleep 1
done

echo '--- evidence: the alert the API reports'
api http://127.0.0.1:8000/v1/alerts | jq -c '.[] | {severity, message, status, device_id}'

echo '--- evidence: the webhook the receiver got'
cat "$work/hook.txt" 2>/dev/null || echo 'the webhook receiver got nothing'

echo '--- evidence: the message the SMTP sink got'
cat "$work/mail.txt" 2>/dev/null || echo 'the SMTP sink got nothing'

echo '--- evidence: what the ingest worker said about delivery'
tail -20 "$work/ingest.log"

alerts=$(api http://127.0.0.1:8000/v1/alerts | jq 'length')
[ "$alerts" -gt 0 ] || { echo 'FAIL no alert was raised'; tail -20 "$work/ingest.log"; exit 1; }
grep -q 'Power over 100 W' "$work/hook.txt" 2>/dev/null || { echo 'FAIL the webhook receiver got no alert payload'; exit 1; }
grep -qi 'Power over 100 W' "$work/mail.txt" 2>/dev/null || { echo 'FAIL the SMTP sink got no alert mail'; exit 1; }
echo 'PASS a breaching reading raised an alert that reached both a webhook receiver and an SMTP sink. No real accounts, no live activation.'
