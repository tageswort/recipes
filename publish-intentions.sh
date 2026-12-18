#!/bin/sh
# Drafts news-based prayer intentions for the coming Sunday, for every calendar and language.
# A combination that fails keeps the intentions of the last good run.
set -eu
cd "$(dirname "$0")"
export PATH="/opt/homebrew/bin:/usr/local/bin:$PATH"

if [ ! -f .private/.env ]; then
    echo "Create .private/.env with TAGESWORT_SITE. See README.md." >&2
    exit 1
fi
set -a
. ./.private/.env
set +a
: "${TAGESWORT_SITE:?Set TAGESWORT_SITE in .private/.env to the document root of the website}"

# On a Sunday this is today; the intentions are for Masses still to come that day elsewhere.
sunday="$(date -v+sun +%F)"
exec go run ./cmd/tageswort -intentions -date "$sunday" -publish "$TAGESWORT_SITE/api/intentions"
