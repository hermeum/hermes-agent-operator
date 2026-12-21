#!/usr/bin/env bash
# Fails when a template reads a .Values path that values.schema.json lacks.
set -euo pipefail

chart=${1:-dist/chart}
schema=$chart/values.schema.json
status=0

paths=$(
  {
    grep -rhoE --exclude-dir=crd '\.Values(\.[A-Za-z_][A-Za-z0-9_]*)+' "$chart/templates" || true
    grep -rhoE --exclude-dir=crd 'index \$?\.Values( "[A-Za-z_][A-Za-z0-9_]*")+' "$chart/templates" |
      { sed -E 's/^index \$?\.Values//; s/ "/./g; s/"//g' || true; } || true
  } | sed -E 's/^\.Values\.//; s/^\.//' | sort -u
)

for path in $paths; do
  if ! jq -e --arg path "$path" '
    reduce ($path | split(".")[]) as $key ({node: ., ok: true};
      if .ok and (.node.properties? == null) and ((.node.type | tostring) | test("object")) and (.node.additionalProperties? != false)
      then .
      elif .ok and (.node.properties[$key]? != null)
      then .node = .node.properties[$key]
      else .ok = false end) | .ok' "$schema" >/dev/null; then
    echo "values.schema.json has no property for .Values.$path" >&2
    status=1
  fi
done
exit $status
