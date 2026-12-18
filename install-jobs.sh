#!/bin/sh
# Installs the scheduled jobs for the current user, with the paths of this checkout and home
# folder. With a folder as argument it only writes the files there, to look at them first.
set -eu
checkout="$(cd "$(dirname "$0")" && pwd)"
agents="${1:-$HOME/Library/LaunchAgents}"
mkdir -p "$agents" "$HOME/Library/Application Support/Tageswort"
escape() { printf '%s' "$1" | sed 's/&/\&amp;/g; s/</\&lt;/g; s/[\\&|]/\\&/g'; }
for template in "$checkout"/launchd/*.plist; do
    name="$(basename "$template")"
    sed "s|@CHECKOUT@|$(escape "$checkout")|g; s|@HOME@|$(escape "$HOME")|g" "$template" > "$agents/$name"
    if [ $# -eq 0 ]; then
        launchctl bootout "gui/$(id -u)/${name%.plist}" 2>/dev/null || true
        launchctl bootstrap "gui/$(id -u)" "$agents/$name"
    fi
    echo "$agents/$name"
done
