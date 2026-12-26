#!/bin/sh
# Run once per target so OS-specific dependencies are included.
set -eu
modules=$(go list -mod=readonly -deps -f '{{with .Module}}{{if not .Main}}{{.Path}} {{.Version}} {{.Dir}}{{end}}{{end}}' ./cmd/lana2a)
printf 'Go standard library and runtime\n'
cat "$(go env GOROOT)/LICENSE"
printf '%s\n' "$modules" | sort -u | while read -r module version dir; do
    [ -n "$module" ] || continue
    printf '\n\n%s %s\n' "$module" "$version"
    found=no
    for file in "$dir"/LICENSE* "$dir"/COPYING* "$dir"/NOTICE*; do
        [ -f "$file" ] || continue
        cat "$file"
        found=yes
    done
    if [ "$found" = no ]; then
        echo "Review missing license for $module before packaging" >&2
        exit 1
    fi
done
