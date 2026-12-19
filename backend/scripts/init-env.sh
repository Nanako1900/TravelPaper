#!/bin/sh
# Generate a local, shell-compatible .env without overwriting existing settings.
set -euC
umask 077
session=$(openssl rand -hex 32)
password=$(openssl rand -hex 32)
while IFS= read -r line; do
    case "$line" in
        SESSION_SECRET=) printf 'SESSION_SECRET=%s\n' "$session" ;;
        POSTGRES_PASSWORD=) printf 'POSTGRES_PASSWORD=%s\n' "$password" ;;
        *) printf '%s\n' "$line" ;;
    esac
done < .env.example > .env
