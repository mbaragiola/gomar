# Gomar deployment and recovery rehearsal

This runbook covers the protected Unix listener shipped by Gomar. Use a
disposable PostgreSQL database and fictional accounts for the release rehearsal.
Customer admission is a separate gate.

## User service deployment

On the inspected Linux installation, three active user services run Gomar,
Caddy and PostgreSQL 16. The service user owns the private state and
release directories under `~/.local/share/turnate-pilot`. A systemd drop-in
selects a staged directory containing `bin/gomar-server`. Inspect the running
process. The newest directory or a guessed `current` link can be wrong.

Run these read-only checks as the service user. Keep the output private.
Review all effective drop-ins locally for the release path, enabled features,
database connection, state, provider files and listener. Do not paste unit
contents, process arguments or environment values into release evidence.

```sh
root="$HOME/.local/share/turnate-pilot"
for unit in turnate-app-gomar turnate-app-proxy turnate-app-postgres; do
  systemctl --user show "$unit" -p ActiveState -p FragmentPath -p DropInPaths
  pid=$(systemctl --user show "$unit" -p MainPID --value)
  readlink "/proc/$pid/exe"
  sha256sum "/proc/$pid/exe"
done
pg="$root/pg16/usr"
LD_LIBRARY_PATH="$pg/lib64:$pg/lib64/pgsql" "$pg/bin/pg_dump" --version
LD_LIBRARY_PATH="$pg/lib64:$pg/lib64/pgsql" "$pg/bin/pg_restore" --version
```

Both bundled clients reported 16.15. The default shell could not load
the private libpq without the library path. Keep the override local to
those commands. Use a private PostgreSQL service entry for each target.
Keep the database socket local to the service account. Check the server
major version, fixture counts, free space and the last verified off-host
copy before scheduling downtime. The presence of backup directories does
not establish a schedule or a successful restore.

### Checkpoint and rollback

The release operator holds the cutover lock. Drain public requests at Caddy
and keep the private recovery route separate. Stop the app and other writers.
Check that the public edge refuses requests and all writer sessions have
closed. Keep PostgreSQL running. Use an empty private checkpoint directory
outside the state tree. Record the active binary digest, configuration
revision, schema versions and last acknowledged write alongside the pair.
Keep service credentials separate from the archive.

The following example assumes the operator set `GOMAR_STATE`, `CHECKPOINT`
and `PGSERVICE` for the source. Use an encrypted backup destination. Stop
on the first error. Never reuse a populated restore target.

```sh
(
  set -eu
  umask 077
  : "${GOMAR_STATE:?}" "${CHECKPOINT:?}" "${PGSERVICE:?}"
  mkdir -m 700 "$CHECKPOINT"
  cd "$CHECKPOINT"
  LD_LIBRARY_PATH="$pg/lib64:$pg/lib64/pgsql" "$pg/bin/pg_dump" \
    --dbname="service=$PGSERVICE" --format=custom --file=database.dump
  tar -C "$GOMAR_STATE" -cf state.tar .
  sha256sum database.dump state.tar > SHA256SUMS
  sha256sum -c SHA256SUMS
)
```

Verify the recorded digests from a separately protected record. Restore
into an empty database on a disposable cluster with the expected roles
already provisioned. Set `RESTORE_SERVICE` to its independent service entry.
Use a fresh state path on that isolated host. Keep outbound jobs disabled.

```sh
(
  set -eu
  umask 077
  : "${CHECKPOINT:?}" "${RESTORE_SERVICE:?}" "${RESTORED_STATE:?}"
  cd "$CHECKPOINT"
  sha256sum -c SHA256SUMS
  mkdir -m 700 "$RESTORED_STATE"
  tar -C "$RESTORED_STATE" -xf state.tar
  LD_LIBRARY_PATH="$pg/lib64:$pg/lib64/pgsql" "$pg/bin/pg_restore" \
    --exit-on-error --single-transaction --dbname="service=$RESTORE_SERVICE" database.dump
)
```

Point the matching server's private configuration at the restored pair.
Run `-check`, then the isolation and file checks below. Test the candidate
on a second copy. If startup exceeds 30 seconds or readiness fails, keep
ingress drained. Restore the previous service drop-in set and verified pair,
reload the user manager and verify the running executable and private health
before reopening Caddy. Reconcile writes after the checkpoint with the owner
before switching if the new release had already accepted traffic.

## Build and initialize

Build the exact release on Fedora with the locked frontend dependencies
and the Go and Node versions in the project. Follow the
[local release checks](README.md#local-release-checks). Record the tested
source tree, merged commit, and binary checksums. Send that artifact from
Fedora to a new inactive directory on the Linux host. Verify the checksums
there before invoking either binary.

```sh
npm ci --prefix frontend
bash scripts/build-app.sh
sha256sum bin/gomar-server bin/gomar-mcp
```

Give the server an isolated PostgreSQL database. Use a private Unix socket or
a single TLS `verify-full` endpoint. Supply `GOMAR_POSTGRES_DSN` through
protected service configuration. Create the app state and runtime directory
on a service-owned filesystem. The socket directory must be mode `0700`.
Its ancestors must be owned by the service user or root and must have no
group or world write access.

Run migrations explicitly with the database migration login. Start the
runtime with its own configured database login after `-check` succeeds.
The process verifies its schema on startup.

```sh
bin/gomar-server -state "$GOMAR_STATE" -init
bin/gomar-server -state "$GOMAR_STATE" -check
```

Rehearse `-init` on both an empty database and a restored copy containing
representative rows. Record row counts, the schema versions, elapsed time,
the available maintenance window, and what to do if the upgrade exceeds it.
The server allows 30 seconds for opening state and verifying or applying
migrations.

## HTTPS and administrator recovery

Create the local administrator through the CLI. Feed the password from
approved secret storage on standard input. Enable the separate recovery realm
only after the administrator can recover the system through private ingress.

```sh
bin/gomar-server -state "$GOMAR_STATE" -create-admin "$GOMAR_ADMIN" < "$GOMAR_ADMIN_PASSWORD_FILE"

bin/gomar-server -state "$GOMAR_STATE" \
  -listen-unix "$GOMAR_SOCKET_DIR/gomar.sock" \
  -unix-https-authority gomar.example.test \
  -enable-admin-recovery-realm -enable-mcp
```

Run the HTTPS proxy and Gomar as the same dedicated operating-system user.
Gomar checks the proxy UID on the protected Unix socket. Set the exact
configured hostname and replace the forwarded scheme with `https`. The proxy
must serve that hostname on the client origin used for sign-in. Keep recovery
routes within the operator network. For customer ingress, deny `/admin` and
`/admin/*` at the public boundary and verify the denial externally.

The app admits two employee sign-ins at a time, with one request per
organization. First password changes have two separate slots and look up the
ticket's organization before starting password work. Each organization can
use one. Provider requests have two shared slots before identity verification. The protected recovery realm has its own single slot. Sites that
enable classic password sign-in have two separate slots for it. Excess work
receives HTTP 429. Admitted sign-ins carry a 15-second context deadline for
database and provider work.

Keep public ingress connection and request budgets separate from the private
recovery ingress. In a disposable check, use two fictional organizations,
start simultaneous sign-ins, and verify that the second organization and the
operator can still sign in. Include successful sign-ins after excess requests
have returned.

The following Caddy example binds a rehearsal to loopback. Supply a test
certificate trusted by the rehearsal client and matching the hostname.
[Caddy reverse proxy reference](https://caddyserver.com/docs/caddyfile/directives/reverse_proxy).

```caddyfile
{
  admin off
  auto_https disable_redirects
}
https://gomar.example.test {
  bind 127.0.0.1
  tls /run/gomar-rehearsal/cert.pem /run/gomar-rehearsal/key.pem
  reverse_proxy unix//run/gomar-rehearsal/socket/gomar.sock {
    header_up Host gomar.example.test
    header_up X-Forwarded-Proto https
    header_up -X-Forwarded-Host
    header_up -Forwarded
  }
}
```

Check `GET /healthz` over TLS before routing traffic. It returns a successful
response only while the database responds. Verify ordinary sign-in, a bounded
entity and outlet list, and denial from a second organization. Verify the
recovery cookie is secure, HTTP-only and scoped to `/admin/`. An app session
must fail to open recovery and a recovery session must fail to open the app.

Use the shipped `gomar-mcp` binary with a read key stored in a private file
and the same trusted HTTPS origin. List the granted organizations, confirm
that an ungranted outlet is absent, and revoke the rehearsal key when done.
Keep provider login, public reservations and all optional write paths off
until their own release checks pass.

## Scoped sales export

In Gomar, select an organization and branch and open **Exportar ventas**.
The native workflow prepares one CSV of recorded POS sales
for one active outlet the requester can export. It includes UTC record
times and ARS minor-unit totals for up to 1,000 sales across at most 31
Buenos Aires dates. It excludes attachments, customers, staff, line items
and all other datasets. Current role and outlet scope apply on every retry
and acknowledgment. The audit retains exact sale IDs and the SHA-256 digest,
so retries produce the same bytes without storing a second CSV copy.

Choose the dates, prepare the CSV, and download it in the signed-in browser.
The requester can then confirm receipt for the exact digest. The record
captures the requester’s statement. Preparing or downloading a file alone
does not record an acknowledgment. The MCP handoff opens the scoped native
page without file data or credentials. This workflow leaves cancellation,
hosted access changes, and retention to the separately agreed process.

## Drain, back up and restore

1. Stop new traffic to the backend and send `SIGTERM`. The protected server
   allows up to 20 seconds to finish in-flight requests. Verify that the edge
   returns an unavailable status while the backend is down.
2. While writers are stopped, take a custom-format PostgreSQL dump and copy
   the private state from the same checkpoint. Record the database name
   privately along with the commit, schema versions and digests of the dump
   and private files. Store the pair together with restricted access.
3. Restore into a new PostgreSQL database and separate state directory.
   Verify digests and modes first, then run `-check` with the matching binary.
   Verify ordinary reads, attachment bytes and permission denials before
   routing clients. Run `bash scripts/qa-postgres.sh --private-restore` to
   repeat the included synthetic checkpoint and restore experiment.
4. For a rollback that crosses a schema change, restore the previous binary
   with its matching database and private-file snapshot. Verify TLS and
   health on the restored process before switching traffic. The previous
   binary refuses an unknown schema version. Use a new private runtime
   directory for the replacement socket.

## Production cutover checklist

Before changing the running release, record its binary, service arguments
and database migration version. Make a checkpoint of the database and
private state as described above. Rehearse startup, upgrade and rollback
on an isolated restore. Run the app there with the restricted runtime
database role. Test health, the workspace and any enabled staff entry
points through the intended HTTPS proxy. Review the database and file
checks before choosing a cutover window.

Serialize cutovers with an operator lock. Install the reviewed service
configuration, apply any required migration using the migration login,
then check the schema with the runtime login. Start the candidate and
verify its running executable against the release record. Check the
public health endpoint, ordinary sign-in, branch isolation and recovery
denial at the public edge. If hosted MCP is enabled, check discovery, an
unauthenticated rejection and a scoped read. Use fixtures for write checks.
If smoke checks fail, restore the previous route, service and compatible
database state using the rehearsed rollback. Keep the previous binary
and verified checkpoint available until recovery has been confirmed.

Record the running commit and the verified checks after cutover. A
database-only migration rehearsal does not replace the private-file
recovery test or the first-owner acceptance check.

## Repeat the isolated checks

Run from the clean release commit after installing the locked frontend.
Use Fedora with Bubblewrap and the PostgreSQL client and server tools.

```sh
python3 -B scripts/qa/test_recovery_cookie.py
bash scripts/qa-postgres.sh
bash scripts/qa-postgres.sh --private-restore
bash scripts/qa-mcp-stock-journey.sh --with-bookings-wiki --with-local-checks
```

Keep the pass manifests with the exact commit. The database suite times
migration from schema 78 with 10,000 synthetic events and checks their
keys and completion state. The restore script exercises the protected
socket as the same-user proxy, verifies recovery on the clean installation
and on a writable sibling restore, and checks that the listener stops.
It verifies the private files and database again on a separate read-only
restore. The browser and packaged MCP journey uses seeded staff, checks
allowed reads and denies other branches and organizations. Run the TLS
edge checks above separately.

The Fedora fixture at `dd137b5` took 1.388 seconds for clean initialization,
5.45 milliseconds for schema 78 to 79 and 0.497 seconds from database
import start to both verified downloads with files already staged. These
figures describe a small local fixture. Time the intended upgrade on a
representative restore before setting a maintenance window.

## Rehearsal evidence

Commit `4d38cea07965e8e109fbcc5c5ed8bbd675ef2e5e` passed a disposable Linux
rehearsal with PostgreSQL 18.3 and Caddy 2.11.9. Fresh migration took 0.14
seconds and the schema check took 0.01 seconds on that fixture. Migration
045 to 046 took 0.01 seconds with 10,000 synthetic intake metadata rows.
The row count stayed intact and the previous binary refused the new schema.
TLS checks
covered database readiness, ordinary and recovery sign-in, exact tenant and
outlet scope, and a packaged MCP read. The edge returned an unavailable
status after protected ingress shut down. The paired restore fixture
recovered the original fictional document and payment receipt with matching
bytes while denying an anonymous and a foreign-outlet read.

## Admit the first owner

Mariano runs this once per new business from a private terminal. Use the
release that matches the database, a fresh CUIT and an unused owner email.
Load GOMAR_POSTGRES_DSN from the protected service environment and set
GOMAR_STATE to its state path. Use a trusted PATH and check local sendmail
delivery first. Stop if mail is unavailable.

```sh
python3 -I scripts/admit-owner.py /absolute/path/to/gomar-server
```

Enter recovery administrator credentials, legal name, CUIT, outlet,
owner email and a unique initial password. Share the password only with
the owner over a private channel. Ask the owner to check the business and
outlet in the email and confirm the eight digits. One attempt expires
after ten minutes. Abort if details differ. Keep credentials and codes
out of shell arguments, tickets and logs.

The command checks the operator again and commits the account, business,
administration membership, first outlet and grant together. The membership
event records the operator, time, business and verified email. If the
command stops, check access history before retrying. Never use SQL to
finish an admission. Have the owner sign in with the verified email and
check the outlet. This path uses local accounts. Keep public signup off.
It adds no billing or provider integration.

The private restore test uses a local mail sink. A wrong answer leaves
no tenant. The right answer grants the first outlet, records the audit
and lets the owner sign in and save documents before recovery.
The separate HTTPS edge check uses a seeded account.

## Guest reservation origin

Enable the origin with `-reservation-publication-secret-file` on the
protected Unix listener. Use an absolute path to an owner-only regular file
containing a 32-byte unpadded base64url secret. Keep direct public reservation
routes disabled when serving this origin.

Give the guest hostname its own HTTPS proxy rule. Forward only
`/_turnate/reservations/*` to the protected socket and return 404 for other
paths on that hostname. Preserve the authorization header on the guest
route, set the configured upstream Host and replace the forwarded scheme
with `https`. Authenticate calls with the service secret. Use a separate
ingress for staff and recovery.

Publish only approved business and branch bindings. Every branch publication
identifies its entity, outlet, venue and revision. A withdrawal increases
the revision and disables the binding. Guests submit the revision they saw
and a booking key. A retry with the same key and input returns the initial
receipt while the publication remains current.
