#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"

key="${MOVIEGO_TMDB_API_KEY:-}"
if [ -z "$key" ] && [ -f "$HOME/.bashrc" ]; then
	key=$(sed -n 's/^[[:space:]]*export[[:space:]]*MOVIEGO_TMDB_API_KEY=//p' "$HOME/.bashrc" | tail -n 1)
	key=${key%\"}
	key=${key#\"}
	key=${key%\'}
	key=${key#\'}
fi
key=$(printf '%s' "$key" | tr -d '[:space:]')
if [ -z "$key" ]; then
	echo "未找到 MOVIEGO_TMDB_API_KEY，请先在环境变量或 ~/.bashrc 中设置" >&2
	exit 1
fi

blob=$(printf '%s' "$key" | rev | base64 | tr -d '\n')
platforms="linux/amd64,windows/amd64"
if [ "$#" -gt 0 ]; then
	platforms="$1"
	shift
fi

MYGO_LDFLAGS="${MYGO_LDFLAGS:+$MYGO_LDFLAGS }-X moviego/internal/tmdb.packagedAPIKey=$blob" \
	go tool mygo build -platform "$platforms" "$@"
