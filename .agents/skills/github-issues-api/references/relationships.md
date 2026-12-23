# Kapcsolatok: függőség, sub-issue, "Relates to"

## Tartalom

- [Közös tudnivalók](#közös-tudnivalók)
- [Függőség: blocked by és blocking](#függőség-blocked-by-és-blocking)
- [Sub-issue és szülő](#sub-issue-és-szülő)
- [Relates to](#relates-to)

## Közös tudnivalók

- A REST-törzsekben az `issue_id` és a `sub_issue_id` az issue numerikus `id`-je (például `7104628397`), nem a száma (`#480`). Beszerzés: `gh api repos/OWNER/REPO/issues/N --jq .id`.
- `gh api`-ban egész számot `-F` küld (típusos mező); a `-f` stringet küld.
- A GraphQL-mutációk node id-t várnak (`I_kw...`): `gh api repos/OWNER/REPO/issues/N --jq .node_id`.
- A listázó végpontok lapoznak (`per_page` legfeljebb 100): `--paginate`.
- Írási jog: fine-grained tokennél "Issues" repository permission, write; olvasáshoz read.
- Az issue JSON-ja összesítőt is ad: `issue_dependencies_summary` (`blocked_by`, `blocking`, `total_blocked_by`, `total_blocking`) és `sub_issues_summary` (`total`, `completed`, `percent_completed`).

## Függőség: blocked by és blocking

Korlát a changelog szerint: kapcsolattípusonként legfeljebb 50 issue (a docs oldalai nem írják).

REST:

| Művelet | Hívás |
|---|---|
| Mi blokkolja N-t | `GET /repos/{owner}/{repo}/issues/{n}/dependencies/blocked_by` |
| Mit blokkol N | `GET /repos/{owner}/{repo}/issues/{n}/dependencies/blocking` |
| N-t blokkolja X | `POST /repos/{owner}/{repo}/issues/{n}/dependencies/blocked_by`, törzs: `issue_id` = X id-je |
| X már nem blokkolja N-t | `DELETE /repos/{owner}/{repo}/issues/{n}/dependencies/blocked_by/{issue_id}` |

A "blocking" irányra nincs írási végpont: "N blokkolja X-et" ugyanaz, mint "X-et blokkolja N", tehát X-en hívod a `blocked_by` POST-ot.

```bash
gh api repos/OWNER/REPO/issues/N/dependencies/blocked_by --jq '[.[].number]'
gh api repos/OWNER/REPO/issues/N/dependencies/blocked_by -F issue_id="$(gh api repos/OWNER/REPO/issues/X --jq .id)"
gh api -X DELETE repos/OWNER/REPO/issues/N/dependencies/blocked_by/BLOCKER_ID
```

GraphQL: `Issue.blockedBy`, `Issue.blocking` (kapcsolatok), mutációk `addBlockedBy(input:{issueId, blockingIssueId})` és `removeBlockedBy(input:{issueId, blockingIssueId})`.

gh: natív. `gh issue create --blocked-by --blocking`, `gh issue edit --add-blocked-by --remove-blocked-by --add-blocking --remove-blocking` (szám vagy URL, vesszővel több), `gh issue view --json blockedBy,blocking`. A gh 2.94.0 óta.

Keresés: `is:blocked`, `is:blocking`, `blocked-by:`, `blocking:`.

## Sub-issue és szülő

Korlát: szülőnként legfeljebb 100 sub-issue, legfeljebb nyolc szint mélység. REST-en a sub-issue a szülővel azonos tulajdonos (owner) alatt lehet.

| Művelet | Hívás |
|---|---|
| Sub-issue-k listája | `GET /repos/{owner}/{repo}/issues/{n}/sub_issues` |
| Szülő | `GET /repos/{owner}/{repo}/issues/{n}/parent` (szülő nélkül 404, "No parent issue found") |
| Hozzáadás | `POST /repos/{owner}/{repo}/issues/{n}/sub_issues`, törzs: `sub_issue_id`, opcionálisan `replace_parent: true` |
| Eltávolítás | `DELETE /repos/{owner}/{repo}/issues/{n}/sub_issue` (egyes szám!), törzs: `sub_issue_id` |
| Sorrend | `PATCH /repos/{owner}/{repo}/issues/{n}/sub_issues/priority`, törzs: `sub_issue_id` és `after_id` vagy `before_id` |
| Új issue szülővel | `POST /repos/{owner}/{repo}/issues`, törzs: `parent_issue_id` (mindkét tárolón triage jog kell) |

```bash
gh api repos/OWNER/REPO/issues/PARENT/sub_issues -F sub_issue_id=CHILD_ID
gh api repos/OWNER/REPO/issues/PARENT/sub_issues -F sub_issue_id=CHILD_ID -F replace_parent=true
gh api -X DELETE repos/OWNER/REPO/issues/PARENT/sub_issue -F sub_issue_id=CHILD_ID
gh api -X PATCH repos/OWNER/REPO/issues/PARENT/sub_issues/priority -F sub_issue_id=CHILD_ID -F after_id=OTHER_CHILD_ID
```

GraphQL: `Issue.subIssues`, `Issue.parent`, `Issue.subIssuesSummary`; mutációk `addSubIssue(input:{issueId, subIssueId vagy subIssueUrl, replaceParent})`, `removeSubIssue(input:{issueId, subIssueId})`, `reprioritizeSubIssue(input:{issueId, subIssueId, afterId vagy beforeId})`; a `createIssue` bemenete `parentIssueId`-t is elfogad.

gh: hozzáadás, eltávolítás és szülő natív: `gh issue create --parent`, `gh issue edit --parent --remove-parent --add-sub-issue --remove-sub-issue`, `gh issue view --json parent,subIssues,subIssuesSummary` (gh 2.94.0 óta). A sorrend (reprioritize) csak `gh api`-val megy.

Keresés: `has:sub-issue`, `no:parent-issue`.

## Relates to

Kapcsolat két issue között blokkolás, duplikáció, tartalmazás vagy lezárás nélkül. Általánosan elérhető (REST, GraphQL, webhook, keresés).

| Művelet | Hívás |
|---|---|
| Lista | `GET /repos/{owner}/{repo}/issues/{n}/relates_to` |
| Hozzáadás | `POST /repos/{owner}/{repo}/issues/{n}/relates_to`, törzs: `issue_id` |
| Eltávolítás | `DELETE /repos/{owner}/{repo}/issues/{n}/relates_to/{issue_id}` |

```bash
gh api repos/OWNER/REPO/issues/N/relates_to --jq '[.[].number]'
gh api repos/OWNER/REPO/issues/N/relates_to -F issue_id=OTHER_ID
gh api -X DELETE repos/OWNER/REPO/issues/N/relates_to/OTHER_ID
```

GraphQL: `Issue.relatesTo`; mutációk `addRelatesTo(input:{issueId, relatedIssueId})`, `removeRelatesTo(input:{issueId, relatedIssueId})`.

gh: nincs natív flag és nincs `--json` mező (gh 2.107.0), csak `gh api`.
