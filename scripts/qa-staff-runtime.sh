#!/usr/bin/env bash
# Exact protected Unix startup and the built ordinary desktop/mobile browser.
# Tests use an isolated database and synthetic settings. No live OAuth call.
set -euo pipefail
umask 077
repo="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)"
cd "$repo"
[[ -n "${GOMAR_DASHBOARD_PLAYWRIGHT:-}" && -n "${GOMAR_DASHBOARD_CHROME:-}" ]]
[[ -d frontend/node_modules && -z "$(git status --porcelain)" ]]
commit="$(git rev-parse HEAD)"
tree="$(git rev-parse HEAD^{tree})"
scratch="$(mktemp -d "$HOME/.gomar-staff-runtime-qa.XXXXXXXX")"
pg="$(realpath "${QA_PG_BIN:-$(pg_config --bindir)}")"
child=
cleanup() {
  if [[ -n "$child" ]]; then kill -TERM "$child" 2>/dev/null || true; wait "$child" || true; fi
  if [[ -s "$scratch/db/postmaster.pid" ]]; then
    "$pg/pg_ctl" -D "$scratch/db" -m fast -w stop >/dev/null
  fi
  rm -rf -- "$scratch"
}
trap cleanup EXIT
mkdir -m 0700 "$scratch/source" "$scratch/pg-sock" "$scratch/http" "$scratch/browser"
git archive "$commit" | tar -x -C "$scratch/source"
cp -a --reflink=auto frontend/node_modules "$scratch/source/frontend/"
export GOPROXY=off GOWORK=off GOENV=off CGO_ENABLED=0
box=(bwrap --die-with-parent --unshare-net --bind / / --dev-bind /dev /dev --proc /proc)
"${box[@]}" bash "$scratch/source/scripts/stage-web.sh"
"${box[@]}" go -C "$scratch/source/app" build -mod=readonly -buildvcs=false -trimpath -o "$scratch/server" .
"$pg/initdb" -D "$scratch/db" --no-locale --auth=trust >/dev/null
"$pg/pg_ctl" -D "$scratch/db" -l "$scratch/db.log" -o "-c listen_addresses= -c unix_socket_directories=$scratch/pg-sock -c unix_socket_permissions=0700 -p 57477" -w start >/dev/null
"$pg/createdb" -h "$scratch/pg-sock" -p 57477 gomar_qa_staff_runtime
db="host=$scratch/pg-sock port=57477 dbname=gomar_qa_staff_runtime user=$(id -un) sslmode=disable"
export GOMAR_POSTGRES_DSN="$db"
state="$scratch/state"
"$scratch/server" -state "$state" -init
"$scratch/server" -state "$state" -check
printf '%s\n' 'Synthetic-Runtime-Only-931-Strong!' | "$scratch/server" -state "$state" -create-admin 'fixture-private-recovery'
"$pg/psql" -X -v ON_ERROR_STOP=1 "$db" <<'SQL' >/dev/null
CREATE ROLE fixture_staff_runtime LOGIN NOSUPERUSER NOCREATEROLE NOCREATEDB NOREPLICATION NOBYPASSRLS NOINHERIT;
REVOKE CONNECT ON DATABASE gomar_qa_staff_runtime FROM PUBLIC;
GRANT CONNECT ON DATABASE gomar_qa_staff_runtime TO fixture_staff_runtime;
GRANT USAGE ON SCHEMA gomar TO fixture_staff_runtime;
GRANT SELECT ON ALL TABLES IN SCHEMA gomar TO fixture_staff_runtime;
GRANT INSERT,DELETE ON gomar.provider_auth_flows TO fixture_staff_runtime;
SQL
export GOMAR_POSTGRES_DSN="host=$scratch/pg-sock port=57477 dbname=gomar_qa_staff_runtime user=fixture_staff_runtime sslmode=disable"
host=product.gomar.test
origin="https://$host"
printf '%s\n' 'synthetic-never-a-provider-secret' > "$scratch/google-secret"
chmod 0600 "$scratch/google-secret"
export GOMAR_AUTH_PUBLIC_ORIGIN="$origin" GOMAR_AUTH_PROVIDERS=google
export GOMAR_AUTH_GOOGLE_CLIENT_ID=staff-runtime-synthetic GOMAR_AUTH_GOOGLE_CLIENT_SECRET_FILE="$scratch/google-secret"
args=(-state "$state" -unix-https-authority "$host" -enable-provider-auth -enable-admin-recovery-realm -provider-only-sign-in -enable-pos)
if timeout 5s "$scratch/server" "${args[@]}" -listen-unix "$scratch/http/old-default.sock" >"$scratch/old-default.log" 2>&1; then
  exit 1
fi
grep -Fq 'configured Google and Microsoft personal providers' "$scratch/old-default.log"
[[ ! -e "$scratch/http/old-default.sock" ]]
socket="$scratch/http/app.sock"
"$scratch/server" "${args[@]}" -listen-unix "$socket" -allow-google-only-sign-in >"$scratch/app.log" 2>&1 &
child=$!
call() {
  curl --noproxy '*' --unix-socket "$socket" -sS --max-time 3 -H 'X-Forwarded-Proto: https' "$@"
}
for _ in {1..80}; do
  if [[ -S "$socket" ]] && call --fail "http://$host/healthz" >"$scratch/health.json" 2>/dev/null; then break; fi
  kill -0 "$child"
  sleep .05
done
grep -Fq '"status":"ok"' "$scratch/health.json"
call --fail "http://$host/api/v1/auth/providers" >"$scratch/options.json"
case "$(call -o /dev/null -w '%{http_code}' "http://$host/api/v1/auth/providers/microsoft/start")" in 404) ;; *) exit 1 ;; esac
case "$(call -o /dev/null -w '%{http_code}' "http://$host/api/v1/public/reservas/fixture")" in 404) ;; *) exit 1 ;; esac
case "$(call -o /dev/null -w '%{http_code}' "http://$host/api/v1/mcp/me")" in 404) ;; *) exit 1 ;; esac
case "$(call -o /dev/null -w '%{http_code}' "http://$host/api/v1/entities")" in 401) ;; *) exit 1 ;; esac
call --fail "http://$host/?entidad=7&local=42" >"$scratch/dashboard.html"
call --fail "http://$host/pos?entidad=7&local=42" >"$scratch/pos.html"
grep -Fq '/static/app.js' "$scratch/dashboard.html"
brand=Gomar
if [[ "${GOMAR_APP_NAME:-}" == Turnate ]]; then brand=Turnate; fi
grep -Fq "<title>$brand · Compras</title>" "$scratch/dashboard.html"
grep -Fq "<title>$brand · Caja</title>" "$scratch/pos.html"
call --fail "http://$host/static/pwa/gomar.webmanifest" | /usr/bin/python3 -c '
import json, sys
manifest = json.load(sys.stdin)
assert manifest["name"] == manifest["short_name"] == sys.argv[1]
assert manifest["id"] == "/"
' "$brand"
call --fail -D "$scratch/csrf.headers" "http://$host/api/v1/auth/csrf" >/dev/null
csrf="$(/usr/bin/python3 - "$scratch/csrf.headers" <<'PY'
from http.cookies import SimpleCookie
from pathlib import Path
import sys
for line in Path(sys.argv[1]).read_text().splitlines():
    if line.lower().startswith('set-cookie:'):
        cookie = SimpleCookie(line.split(':', 1)[1].strip())
        if 'csrftoken' in cookie:
            print(cookie['csrftoken'].value)
            break
else:
    raise SystemExit('missing CSRF cookie')
PY
)"
call --fail -X POST -H "Origin: $origin" -H "Cookie: csrftoken=$csrf" -H "X-CSRFToken: $csrf" \
  "http://$host/api/v1/auth/providers/google/start" >"$scratch/start.json"
case "$(call -o /dev/null -w '%{http_code}' -X POST -H "Origin: $origin" -H "Cookie: csrftoken=$csrf" -H "X-CSRFToken: $csrf" "http://$host/api/v1/auth/login")" in 403) ;; *) exit 1 ;; esac
/usr/bin/python3 - "$scratch" "$origin" <<'PY'
from pathlib import Path
from urllib.parse import parse_qs, urlsplit
import json
import sys

root, origin = Path(sys.argv[1]), sys.argv[2]
options = json.loads((root / 'options.json').read_bytes())
assert [p['id'] for p in options['providers']] == ['google']
assert options['google_only_enabled'] is True
assert all(options[k] is False for k in ['local_password_enabled', 'employee_password_enabled', 'admin_recovery_enabled'])
url = urlsplit(json.loads((root / 'start.json').read_bytes())['authorization_url'])
assert (url.scheme, url.netloc, url.path) == ('https', 'accounts.google.com', '/o/oauth2/v2/auth')
query = parse_qs(url.query)
assert query['redirect_uri'] == [origin + '/api/v1/auth/providers/google/callback']
assert query['scope'] == ['openid'] and query['code_challenge_method'] == ['S256']
assert all(len(query[k][0]) == 43 for k in ['state', 'nonce', 'code_challenge'])
assert not {'login_hint', 'prompt', 'hd'}.intersection(query)
PY
printf '%s\n' 'PASS: exact main, non-DDL runtime, HTTPS/Unix ingress, explicit Google-only profile and pinned synthetic launch; no OAuth contacted'
bwrap --die-with-parent --unshare-net --ro-bind / / --bind "$scratch" "$scratch" --dev-bind /dev /dev --proc /proc \
  env HOME="$scratch/browser" TMPDIR="$scratch/browser" node "$scratch/source/scripts/qa/staff_dashboard_browser.cjs" "$scratch/source/var/static"
[[ "$(git rev-parse HEAD)" == "$commit" && -z "$(git status --porcelain)" ]]
printf 'commit %s tree %s\n' "$commit" "$tree"
sha256sum "$scratch/server"
cleanup
trap - EXIT
printf '%s\n' 'PASS: exact staff runtime, desktop/mobile synthetic browser and all disposable state cleaned'
