# Installing Glimmer

Stage 1 was "a way in": a published image, a compose file and an installer. Stage 2 added the update
watcher, so the box moves to a new image without a shell session. What runs is still the skeleton on the
box, behind `tailscale serve`, with a container health check that is the binary asking itself. The reading
pane does not exist yet; `PLAN.md` has the order.

Nothing here compiles. CI builds the image for `linux/amd64` and `linux/arm64` on a green `main` and
pushes it to GHCR; the potato pulls a finished digest (AGENTS.md, `docs/CI.md`).

## 1. What runs, and where

| Thing | Where |
|---|---|
| `ghcr.io/autumnsgrove/glimmer` | the image, two architectures, `:latest` and `:r<count>.<sha>` |
| `~/Glimmer` | the checkout the installer runs from, and where `data/`, `update-signal/` and `.env` live |
| `~/Glimmer/data/glimmer.db` | the library: SQLite, WAL, mode `0600`, mounted at `/data` in the container |
| `~/Glimmer/data/sources/` | the files that books were made from, one per document, mode `0600`: kept so a parse can be corrected without uploading again (`docs/BACKUP.md` says it is not in the nightly backup) |
| `glimmer-update.path`, `glimmer-tick.timer` | the host's update watcher, outside every container (`docs/UPDATE.md`) |
| `glimmer-bridge.socket` | when Harbor's `harbor_egress` network exists on the box: one socket on its gateway forwarding to the bearer-only consumer listener, for containers that cannot reach the host's loopback |
| `127.0.0.1:8900` | the player and consumer listener, on the host's loopback, behind `tailscale serve` |
| `127.0.0.1:8901` | the bearer-only consumer listener, on the host's loopback: the bridge's destination, which refuses the Tailscale header (`D61`) |
| `tailscale serve` | the only way in from the tailnet |

The process binds loopback and refuses any other address at startup (`cmd/glimmer`, `checkLoopback`). The
container therefore joins the host's network (`network_mode: host` in `docker-compose.yml`) rather than
publishing a port: a published port would mean the process binding `0.0.0.0` inside the container, which
is exactly what the invariant forbids. The listener is loopback either way, and nothing on the LAN can
reach it.

A service that runs in a container on the same box (Harbor, the first consumer) cannot reach that loopback
address through its own network, and the tailnet door is bound to the tailnet interface. On a box that has
Harbor's `harbor_egress` network, `deploy/install.sh` therefore installs `glimmer-bridge.socket` and
`glimmer-bridge.service`: a socket on the network's gateway address that systemd-socket-proxyd forwards to
`127.0.0.1:8901`. That second loopback listener accepts bearer tokens only and refuses `Tailscale-User-Login`
outright, so a container behind the bridge can never forge the browser door the way it could on the tailnet
listener. The app still binds loopback only; the bridge owns the network-facing socket.

## 2. First install on the box

As the user who will own the install, not root:

```bash
git clone https://github.com/AutumnsGrove/glimmer ~/Glimmer
~/Glimmer/deploy/install.sh
```

`deploy/install.sh` checks docker, the compose plugin and the `docker` group, checks port 8900 is free,
creates `~/Glimmer/data` and `~/Glimmer/update-signal`, writes `~/Glimmer/.env` (mode `0600`, never
overwritten, though a missing `GLIMMER_BACKUP_REMOTE` line is appended), pulls the image, **writes the
pulled digest back into `GLIMMER_IMAGE`**, installs and enables the watcher's systemd units, starts the
container, and waits for it to report healthy. `--dry-run` prints every step; `--no-start` prepares and
stops. The units are the only thing it needs sudo for.

Then make it reachable, from the potato:

```bash
tailscale serve --bg --https=8900 http://127.0.0.1:8900
```

and open it from a phone on the tailnet. `/healthz` answers `{"status":"ok","version":"r<count>.<sha>"}`
and nothing else, so the version in the response names the commit the image was built from.

Installed this way on the potato on 2026-12-09, as `r50.0969b91`, digest
`sha256:c4de9f0b…` pinned in `~/Glimmer/.env`, serving
`https://lepotato.taild95077.ts.net:8900` to the tailnet only. The watcher was installed later the same
day by re-running `deploy/install.sh`, and the first real `systemctl start glimmer-update.service` after
that moved the box from `r50.0969b91` to `r61.e057aeb` (`sha256:8105cdbd…`) with `result: ok` 24 s after
`systemctl start`, 10 s of it the pull, which is what the handshake looks like when nothing is wrong.
`docs/UPDATE.md` §6 has the rollback drill that ran straight afterwards.

Stage 3 was the first update that created anything: the watcher moved the box from `r61.e057aeb` to
`r74.2a5b5ce` (`sha256:9798e60c…`), the server migrated `~/Glimmer/data/glimmer.db` to schema 1 on open,
and `doctor` named all five checks as `ok`. The snapshot path that a rollback depends on was then
checked by hand, once, on the box: `glimmer snapshot` wrote `data/backups/pre-update.db` (120.0 KiB), the
container was stopped, the file copied over `data/glimmer.db`, the container started, and it came back
healthy with `doctor` still green. That is the only exercise this path has had with a database in it;
the drill in `docs/UPDATE.md` §6 was run before a database existed, so it skipped the step.

## 3. The voice box, from the box

This was verified by hand in both directions separately before it was ever one path. On 2026-12-11 the whole
chain carried a real narration with two boxes in it (`docs/spikes/2026-12-11-mini-voicebox.md`). It was
measured on the potato on 2026-12-09: a 103-character sentence came back as 89,088 bytes of
MPEG-2 Layer III, exactly 232 frames at 384 bytes, which at 24 kHz mono and 128 kbps is **5.568 s of
audio** synthesised in **1.6 s** inside a **1.9 s round trip** (RTF about 0.29).
`/v1/audio/speech/timed`, same sentence, returned `duration_s` 5.568 and `speak_ms` 1597 with 17 word
timings that slice the input exactly. (An earlier probe of a four-word sentence is what produced
1.896 s and 387 ms; those numbers belong to that sentence, not this one.)
From the potato, with `GLIMMER_TTS_URL` in `~/Glimmer/.env`:

```bash
set -a && . ~/Glimmer/.env && set +a
curl -fsS "$GLIMMER_TTS_URL/health"
curl -fsS -o /tmp/glimmer-probe.mp3 "$GLIMMER_TTS_URL/v1/audio/speech" \
  -H 'Content-Type: application/json' \
  -d '{"model":"kokoro-82m","voice":"af_heart","input":"Glimmer is awake."}'
ls -l /tmp/glimmer-probe.mp3    # tens of KB of MP3, not an HTML error page
```

**The name has to resolve on the potato, and MagicDNS is not what does it.** `resolv.conf` there points at
AdGuard on `127.0.0.1`. As of 2026-12-11 AdGuard answers for `.ts.net` itself: the potato has no `taild95077`
lines in `/etc/hosts`, and `getent hosts` still resolves both boxes. If that ever stops, the fallback is a pin,
which is enough because tailnet addresses are stable and TLS still verifies against the name:

```
100.94.193.102 autumns-macbook-air-2.taild95077.ts.net
100.114.120.17 mini.taild95077.ts.net
```

A missing pin is worth being precise about, because the failure is **not** a loud one. The chain probes each
entry with a 500 ms deadline and a circuit breaker, so an entry that cannot be resolved is skipped as
unhealthy and synthesis falls through to OpenRouter. A missing pin therefore costs the free path and spends
money quietly, which is worse than an error.

`voicebox/README.md` has the other side: the launchd job each Mac runs and the tailnet address it serves.

**Two boxes.** The mini is the second box (2026-12-11, `docs/spikes/2026-12-11-mini-voicebox.md`), and
`GLIMMER_TTS_URL` takes a comma-separated list in order. The Air stays first because it is awake far more
often:

```
GLIMMER_TTS_URL=https://autumns-macbook-air-2.taild95077.ts.net:8880,https://mini.taild95077.ts.net:8880
```

`GET /api/v1/voices` shows one entry per box with `online` (a live probe), `failures` and `last_error`,
which is how you tell whether the second one is actually being tried. An entry that is unreachable is
skipped without an error.

## 4. The secrets file

`~/Glimmer/.env`, mode `0600`, never committed, never copied into the image (`.dockerignore` excludes it,
and the image holds no secrets at all today). The names, from `PLAN.md`:

```
GLIMMER_OPENROUTER_KEY=
GLIMMER_TTS_URL=
GLIMMER_TTS_KEY=
GLIMMER_TOKEN_<CONSUMER>=
GLIMMER_VAULT_URL=
GLIMMER_VAULT_KEY_ID=
GLIMMER_VAULT_SECRET=
GLIMMER_INGEST_TOKEN=
GLIMMER_INGEST_URL=
```

Each slice adds a variable to `docker-compose.yml` in the same commit that first reads it, so the
container holds exactly what the binary uses. Today that is `GLIMMER_TTS_URL`, `GLIMMER_TTS_KEY`,
`GLIMMER_OPENROUTER_KEY`, `GLIMMER_TOKEN_HARBOR`, the `GLIMMER_VAULT_*` trio, `GLIMMER_INGEST_TOKEN`,
`GLIMMER_INGEST_URL` and `GLIMMER_SIGNAL_DIR`:

- `GLIMMER_TTS_URL` is the voice boxes in the order they are tried, one address or several separated by
  commas, for example `https://autumns-macbook-air-2.taild95077.ts.net:8880,https://mini.taild95077.ts.net:8880`.
  The first that is awake answers; a box that fails three times in a row is skipped for five minutes.
- `GLIMMER_TTS_KEY` is optional, sent as a bearer token to every box if it is set.
- `GLIMMER_OPENROUTER_KEY` puts the paid fallback in the chain, after the boxes (D35). It is only asked when no
  box answers, it records a whole chapter in one request (about three thousand words at a time), and it costs
  about $0.05 an audio-hour. Unset or empty, it is not in the chain and nothing is ever sent to it. A chapter
  past that size is requested in parts, which the player plays in order, so the limit is per request rather
  than per chapter; a single sentence longer than the budget is refused with a message saying so.
- `GLIMMER_TOKEN_<CONSUMER>` is a service consumer's bearer token (`D59`). The suffix is the consumer's name:
  `GLIMMER_TOKEN_HARBOR` lets Harbor call `/api/v1` and `/audio` with `Authorization: Bearer <token>` while
  the player's `Tailscale-User-Login` door stays as it was. Glimmer hashes the value at startup and keeps no
  plaintext after that; the logs name the consumer, never the token. A blank value is not a token. Revoking
  is one command: blank the line in `~/Glimmer/.env` and recreate the container
  (`docker compose up -d --force-recreate` in `~/Glimmer`), after which the old value opens nothing.
- `GLIMMER_VAULT_URL`, `GLIMMER_VAULT_KEY_ID` and `GLIMMER_VAULT_SECRET` are the app's own read-only view of
  the audio bucket in R2 (`D63`, `docs/BACKUP.md` §2). They are optional and only work as a trio: with all three
  set, a recording the working set has evicted is fetched back from the vault when a chapter needs it; with all
  three blank the fetch is off and a missing recording is the 503 it has always been. `GLIMMER_VAULT_URL` is the
  S3 endpoint (`https://<account id>.r2.cloudflarestorage.com`), and `GLIMMER_VAULT_BUCKET` is optional and
  defaults to `glimmer-backups`. Half a set, or a URL that is not https, is a warning and the fetch stays off,
  so a typo cannot stop the library from opening.
- `GLIMMER_INGEST_TOKEN` is the token the notebook minted for glimmer (`ink ingest-token mint glimmer`,
  ink `docs/INGEST.md`, D64). Only `glimmer export -push` reads it, and it is never printed, logged or put in
  an error. `GLIMMER_INGEST_URL` is the notebook's base URL and defaults to `http://127.0.0.1:8902` (both apps
  use the host network on the potato). Leaving both blank turns nothing on and breaks nothing: the standalone
  export needs no network. Revoking is `ink ingest-token revoke glimmer` on the notebook's side.
- `GLIMMER_SIGNAL_DIR` is the folder shared with the update watcher (`D20`, `D42`). `docker-compose.yml` sets it
  to `/update-signal` and mounts the host's `~/Glimmer/update-signal` there, writable while the rest of the
  container stays read-only. It is not a `.env` secret; leave it alone unless the install moved.

`doctor` reports each entry as `present`, `empty` or `missing`, and never a value. A missing
`GLIMMER_TTS_URL` is a warning (the library opens and reads, but nothing can be narrated); an optional
variable that is not set says `missing` and is not a failure; and a blank line, a consumer token included,
says `empty` and is a warning, because someone wrote the name and left it empty.

## 5. Updating

From the box, without touching anything by hand:

```bash
sudo systemctl start glimmer-update.service
cat ~/Glimmer/update-signal/result
```

The watcher resolves `:latest` on GHCR, pins the digest it found in `.env`, pulls, recreates the
container, waits up to 120 s for it to report healthy, and writes a result on every path an update can
take. If the new image
never becomes healthy, the previous digest and the database snapshot go back and the result says what
happened. Signal files, the snapshot rule, the rollback drill and the journal commands are in
`docs/UPDATE.md`.

Two things still done by hand:

- **Rolling back deliberately** is the same unit with `GLIMMER_UPDATE_TAG` set to another tag in the same
  repository; the drill in `docs/UPDATE.md` §6 is the worked example.
- **A first start with no watcher**, on a machine without systemd, is the old sequence: `git pull`,
  `docker compose pull && docker compose up -d`.

`GLIMMER_IMAGE` is pinned to a digest, so `docker compose pull` fetches that digest; to move to a newer
image by hand, delete the `GLIMMER_IMAGE` line in `.env` and run `deploy/install.sh` again, which pulls
`:latest` and pins whatever it got.

## 6. When something is wrong

```bash
cd ~/Glimmer
docker compose ps                    # is it up, and what does health say
docker compose logs --tail 50 glimmer
docker compose exec glimmer /app/glimmer healthcheck   # the same probe the image's HEALTHCHECK runs
docker compose exec glimmer /app/glimmer doctor        # data, database, disk and config, by name
```

`doctor` is the first thing to run when something is wrong that is not obviously the network: it opens the
database read-only, checks it with SQLite's own `quick_check`, reports the schema version, the disk floor and
which secrets are present by name, and exits non-zero when a check failed. It never repairs anything and never
prints a secret value, so its output is safe to paste into an issue.

Documents sent by another app through the service API carry that app's name as their `origin` (`harbor`,
`ink`, `polaris`); documents added in Glimmer have none and stay in Mine. Ones that arrived before the field
existed can be listed and given an origin by hand:

```bash
docker compose exec glimmer /app/glimmer origin                          # id, title, added, newest first
docker compose exec glimmer /app/glimmer origin -id <id> -origin harbor  # set one
docker compose exec glimmer /app/glimmer origin -id <id> -origin ink     # or another app
```

- **It exits immediately with "address ... is not loopback"**: something passed a non-loopback address.
  That is the invariant working, not a bug (`AGENTS.md`).
- **It restarts forever with "bind: address already in use"**: port 8900 is taken on the host. With
  host networking there is no mapping to move; find the other listener.
- **Health stays `unhealthy`**: the container is up but `/healthz` is not answering, which for this
  binary means it is not listening at all. Read the log.
- **The image will not pull**: the GHCR package is private. Make it public on GitHub (Packages,
  `glimmer`, Package settings), or authenticate the box to GHCR.
- **An update did nothing**: read `~/Glimmer/update-signal/result` first. `"skipped"` means the box was
  already on that digest. A `failed` detail names the step, and `journalctl -u glimmer-update.service` has
  the full log of it. `docs/UPDATE.md` §4 has the path by path behaviour.
- **The watcher is not installed**: `systemctl is-active glimmer-update.path`. If it is `inactive` or the
  unit is missing, run `deploy/install.sh` again on the box; that step is idempotent.
- **`doctor` says the database is at a different schema version**: the box is older than the database. That
  happens after an update that brought migrations and was then rolled back, and it is why the watcher takes a
  snapshot before pulling; start the current image, which migrates forward once.
- **`doctor` names a file that is not `glimmer.db`**: `GLIMMER_DATA_DIR` and the `./data` mount have drifted
  apart. The container sets it to `/data` in `docker-compose.yml`; a checkout defaults to `./data`.
