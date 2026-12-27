#!/bin/sh
# Prints the licences of the third-party software in the server. Those of the web app come
# from web/licenses.mjs. The Dockerfile puts both into the image.
set -eu
cd "$(dirname "$0")/.."

section() { # name, folder with the licence files
	files=$(find "$2" -maxdepth 1 -type f \( -iname 'licen[cs]e*' -o -iname 'copying*' -o -iname 'notice*' \) | sort)
	[ -n "$files" ] || { echo "no licence found for $1 in $2" >&2; exit 1; }
	printf '\n%s\n%s\n' "================================================================================" "$1"
	for file in $files; do printf '\n'; cat "$file"; done
}

echo "CombNote contains the following third-party software."
section "Go" "$(go env GOROOT)"
go list -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/combnote | sort -u |
	while read -r path version dir; do section "$path $version" "$dir"; done
section "Swagger UI" internal/apidocs/swagger-ui
