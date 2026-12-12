#!/bin/sh
# Dev only: build ./cmd/server, run it, and rebuild + restart when Go sources change.
# Runs inside golang:alpine with the repo mounted at /app (docker-compose.override.yml).
# A failed build keeps the last good binary running; if the service exits, so does
# this script, and the compose restart policy takes over.
set -u
BIN=/tmp/app
STAMP=/tmp/.last-build
INTERVAL="${GO_WATCH_INTERVAL:-1}"
WATCH=". /app/packages"
pid=""

changed() { [ -n "$(find $WATCH \( -name node_modules -prune \) -o \( -name '*.go' -o -name go.mod -o -name go.sum \) -newer "$STAMP" -print 2>/dev/null | head -n 1)" ]; }
build() { touch "$STAMP.next"; go build -o "$BIN.new" ./cmd/server && mv "$BIN.new" "$BIN"; ok=$?; mv "$STAMP.next" "$STAMP"; return $ok; }
start() { "$BIN" & pid=$!; }
stop() { [ -n "$pid" ] && kill "$pid" 2>/dev/null && wait "$pid" 2>/dev/null; pid=""; }
trap 'stop; exit 0' TERM INT

build || exit 1
start
while sleep "$INTERVAL"; do
  kill -0 "$pid" 2>/dev/null || { wait "$pid"; exit $?; }
  if changed; then
    echo "[go-watch] change detected, rebuilding"
    if build; then stop; start; else echo "[go-watch] build failed, keeping the running version"; fi
  fi
done
