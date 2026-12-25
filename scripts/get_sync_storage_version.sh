#!/usr/bin/env bash
FLOOR=$(grep 'syncStorageVersion\s*=' syncstorage/runner.go | sed 's/.*= "\([^"]*\)".*/\1/')
bash "$(dirname "$0")/resolve-sync-storage-version.sh" "$FLOOR"
