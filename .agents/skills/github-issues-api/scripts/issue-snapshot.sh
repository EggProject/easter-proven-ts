#!/usr/bin/env bash
# Read-only snapshot of one issue's planning state: native status, type, parent,
# sub-issues, blocked-by, blocking, relates-to and issue field values.
# Usage: issue-snapshot.sh OWNER/REPO ISSUE_NUMBER
# Only GET requests are sent. Prints one JSON object.
set -euo pipefail

repo="${1:?usage: issue-snapshot.sh OWNER/REPO ISSUE_NUMBER}"
number="${2:?usage: issue-snapshot.sh OWNER/REPO ISSUE_NUMBER}"
base="repos/${repo}/issues/${number}"

numbers() {
  gh api --paginate "$1?per_page=100" --jq '[.[].number]' | jq -s 'add // []'
}

issue="$(gh api "${base}")"
# GET parent answers 404 "No parent issue found" when the issue has no parent,
# and gh still prints the error body on stdout. Any other failure stops the
# script: "no parent" must not stand for "could not be read". The reason that gh
# gives on stderr waits in a file, because it is printed only for such a failure.
# The template is written out: without one, mktemp of macOS ignores TMPDIR.
parent_error="$(mktemp "${TMPDIR:-/tmp}/issue-snapshot-XXXXXX")"
trap 'rm -f "${parent_error}"' EXIT
if parent="$(gh api "${base}/parent" --jq '.number' 2>"${parent_error}")"; then
  :
elif [[ "$(jq -r '.status' <<<"${parent}" 2>/dev/null)" == 404 ]]; then
  parent=null
else
  echo "the parent of issue ${number} cannot be read: ${parent:-no answer}" >&2
  cat "${parent_error}" >&2
  exit 1
fi
subs="$(numbers "${base}/sub_issues")"
blocked_by="$(numbers "${base}/dependencies/blocked_by")"
blocking="$(numbers "${base}/dependencies/blocking")"
relates_to="$(numbers "${base}/relates_to")"
fields="$(gh api --paginate "${base}/issue-field-values?per_page=100" \
  --jq '[.[] | {issue_field_id, data_type, value: (.value | if type == "object" then .name elif type == "array" then map(if type == "object" then .name else . end) else . end)}]' \
  | jq -s 'add // []')"

jq -n \
  --argjson issue "${issue}" \
  --argjson parent "${parent}" \
  --argjson subs "${subs}" \
  --argjson blocked_by "${blocked_by}" \
  --argjson blocking "${blocking}" \
  --argjson relates_to "${relates_to}" \
  --argjson fields "${fields}" \
  '{
    number: $issue.number,
    node_id: $issue.node_id,
    id: $issue.id,
    state: $issue.state,
    state_reason: $issue.state_reason,
    status: $issue.status,
    type: ($issue.type.name // null),
    parent: $parent,
    sub_issues: $subs,
    sub_issues_summary: $issue.sub_issues_summary,
    blocked_by: $blocked_by,
    blocking: $blocking,
    issue_dependencies_summary: $issue.issue_dependencies_summary,
    relates_to: $relates_to,
    field_values: $fields
  }'
