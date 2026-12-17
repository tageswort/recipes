#!/bin/sh
# Publishes today's and tomorrow's reflections for every calendar.
# Runs are safe to repeat: a saved reflection stays the same.
set -eu
cd "$(dirname "$0")"
export PATH="/opt/homebrew/bin:/usr/local/bin:$PATH"

if [ ! -f .private/.env ]; then
    echo "Create .private/.env with DATABASE_URL and TAGESWORT_SITE. See README.md." >&2
    exit 1
fi
set -a
. ./.private/.env
set +a
: "${TAGESWORT_SITE:?Set TAGESWORT_SITE in .private/.env to the document root of the website}"

set --
[ ! -f .private/news.json ] || set -- "$@" -news .private/news.json
[ ! -f .private/theme-weights.json ] || set -- "$@" -theme-weights .private/theme-weights.json
exec go run ./cmd/tageswort -date "$(date +%F)" -days 2 -all-calendars -publish "$TAGESWORT_SITE/api/reflections" "$@"
