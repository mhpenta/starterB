#!/bin/sh
set -eu

# Preserve argument boundaries so the health check uses the same config file,
# server mode, and CLI overrides as the running process.
umask 077
printf '%s\000' "$@" > /tmp/server-startup.args
exec /app/starter-b "$@"
