# Issue típusok, issue fields és javaslatok

## Tartalom

- [Issue típus egy issue-n](#issue-típus-egy-issue-n)
- [Szervezeti issue típusok kezelése](#szervezeti-issue-típusok-kezelése)
- [Issue fields: a mezők](#issue-fields-a-mezők)
- [Issue fields: értékek egy issue-n](#issue-fields-értékek-egy-issue-n)
- [Javaslatok (issue suggestions)](#javaslatok-issue-suggestions)

## Issue típus egy issue-n

- Olvasás: az issue JSON `type` mezője (objektum `name`-mel, vagy `null`); GraphQL `Issue.issueType`.
- Beállítás REST-en: `PATCH /repos/{owner}/{repo}/issues/{n}`, `type` = a típus neve (string), vagy objektum: `value`, `rationale`, `suggest`, `confidence`. Létrehozáskor `POST /repos/{owner}/{repo}/issues` `type` mezője.
- Push jog nélkül a típusváltozást a szerver csendben eldobja: visszaolvasással ellenőrzöd.
- Szűrés: `GET /repos/{owner}/{repo}/issues?type=Bug`.
- GraphQL: `updateIssueIssueType(input:{issueId, issueTypeId})`, `issueTypeId: null` törli; a `createIssue` és az `updateIssue` `issueTypeId`-t is elfogad.

```bash
gh api -X PATCH repos/OWNER/REPO/issues/N -f type=Bug
gh api repos/OWNER/REPO/issues/N --jq '.type.name'
```

gh: natív. `gh issue create --type`, `gh issue edit --type` és `--remove-type`, `gh issue list --type`, `gh issue view --json issueType` (gh 2.94.0 óta).

## Szervezeti issue típusok kezelése

| Művelet | Hívás | Classic token scope |
|---|---|---|
| Lista | `GET /orgs/{org}/issue-types` | `read:org` |
| Létrehozás | `POST /orgs/{org}/issue-types` (`name`, `is_enabled` kötelező) | `admin:org` |
| Módosítás | `PUT /orgs/{org}/issue-types/{issue_type_id}` | `admin:org` |
| Törlés | `DELETE /orgs/{org}/issue-types/{issue_type_id}` | `admin:org` |

Fine-grained token: "Issue Types" organization permission. Korlát a changelog szerint: legfeljebb 25 típus (a docs oldalai nem írják). GraphQL: `Organization.issueTypes`, `Repository.issueTypes`, mutációk `createIssueType`, `updateIssueType`, `deleteIssueType`. gh: nincs natív parancs, csak `gh api`.

## Issue fields: a mezők

Szervezeti (vagy személyes fiókhoz tartozó) típusos metaadat-mezők, alapból: Priority, Effort, Start date, Target date. Adattípus: `text`, `number`, `date`, `single_select`, `multi_select`. Csak issue-n működnek, pull requesten nem. A "Restricted" láthatóságú mezőt csak a tagok és a közreműködők látják.

| Művelet | Hívás | Classic token scope |
|---|---|---|
| Lista | `GET /orgs/{org}/issue-fields` | `read:org` |
| Létrehozás | `POST /orgs/{org}/issue-fields` (`name`, `data_type`; select típusnál `options`) | `admin:org` |
| Módosítás | `PATCH /orgs/{org}/issue-fields/{issue_field_id}` | `admin:org` |
| Törlés | `DELETE /orgs/{org}/issue-fields/{issue_field_id}` | `admin:org` |

Fine-grained token: "Issue Fields" organization permission.

```bash
gh api orgs/ORG/issue-fields --jq '[.[] | {id, name, data_type, options: [.options[]?.name]}]'
```

GraphQL: `Organization.issueFields` és `Repository.issueFields` (union: `IssueFieldText`, `IssueFieldNumber`, `IssueFieldDate`, `IssueFieldSingleSelect`, `IssueFieldMultiSelect`), mutációk `createIssueField`, `updateIssueField`, `deleteIssueField`. A GraphQL-id-k (`IFSS_...`, opció: `IFSSO_...`) mások, mint a REST egész id-k.

```bash
gh api graphql -f query='
{ organization(login:"ORG") { issueFields(first:50) { nodes {
    __typename
    ... on IssueFieldSingleSelect { id name options { id name } }
    ... on IssueFieldDate { id name }
    ... on IssueFieldText { id name }
    ... on IssueFieldNumber { id name }
} } } }'
```

gh: nincs natív parancs, csak `gh api`.

## Issue fields: értékek egy issue-n

| Művelet | Hívás | Hatás |
|---|---|---|
| Lista | `GET /repos/{owner}/{repo}/issues/{n}/issue-field-values` | elemenként `issue_field_id`, `data_type`, `value` |
| Hozzáadás | `POST .../issue-field-values`, törzs: `issue_field_values: [{field_id, value}]` | a megadottakat beírja, a többit meghagyja; **üres tömb az összes értéket törli** |
| Csere | `PUT .../issue-field-values` | **az összes meglévő értéket lecseréli** a megadottakra |
| Egy érték törlése | `DELETE .../issue-field-values/{issue_field_id}` | csak azt az egy mezőt üríti |

- A `value` alakja: text: string; number: szám; date: ISO 8601 dátum; single_select: az opció **neve**; multi_select: opciónevek tömbje (a PUT leírása csak string vagy szám értéket enged).
- Push jog kell, különben 403. Fine-grained token: "Issues" repository permission, write.
- Az issue PATCH és POST törzse is fogad `issue_field_values`-t; PATCH-nél elemenként `rationale`, `suggest`, `confidence` (`low`, `medium`, `high`) is megadható. Létrehozáskor, ha a tulajdonosnál nincs bekapcsolva issue field, az értékeket a szerver csendben eldobja.
- Tömböt és objektumot JSON-törzzsel küldesz (`--input`), mert a `-F` kulcs=érték alak erre nehézkes.

```bash
gh api repos/OWNER/REPO/issues/N/issue-field-values

# egy mező beállítása a többi meghagyásával (POST)
gh api -X POST repos/OWNER/REPO/issues/N/issue-field-values --input - <<'JSON'
{"issue_field_values": [{"field_id": PRIORITY_FIELD_ID, "value": "High"}]}
JSON

# egy mező ürítése
gh api -X DELETE repos/OWNER/REPO/issues/N/issue-field-values/PRIORITY_FIELD_ID
```

GraphQL: `Issue.issueFieldValues` (union: `IssueFieldTextValue`, `IssueFieldNumberValue`, `IssueFieldDateValue`, `IssueFieldSingleSelectValue`, `IssueFieldMultiSelectValue`); mutáció `setIssueFieldValue(input:{issueId, issueFields:[{fieldId, textValue | numberValue | dateValue | singleSelectOptionId | multiSelectOptionIds, delete}]})`, továbbá `createIssueFieldValue`, `updateIssueFieldValue`, `deleteIssueFieldValue`. GraphQL-ben a single select az opció **node id-jét** várja, REST-en a **nevét**.

```bash
gh api graphql -f query='
mutation($issue: ID!, $field: ID!, $option: ID!) {
  setIssueFieldValue(input: {issueId: $issue, issueFields: [{fieldId: $field, singleSelectOptionId: $option}]}) {
    issue { number }
  }
}' -f issue=ISSUE_NODE_ID -f field=FIELD_NODE_ID -f option=OPTION_NODE_ID
```

Keresés: `field.priority:high`, `field."target date":>=2026-03-01`. gh: nincs natív flag és nincs `--json` mező, csak `gh api`.

## Javaslatok (issue suggestions)

Agent által javasolt változás (típus, címke, mező, hozzárendelt, lezárás), amelyet ember hagy jóvá vagy utasít el. Csak akkor érhető el, ha a funkció be van kapcsolva a tárolóban; csak issue-n.

- Javaslat írása: az issue PATCH `type` objektumában vagy `issue_field_values` elemében `suggest: true`; a GraphQL `closeIssue` bemenete `isSuggestion`-t fogad.
- Lista: `GET /repos/{owner}/{repo}/issues/{n}/suggestions` (alapból csak a `pending`; `state`: `pending`, `applied`, `approved`, `dismissed`, `replaced`, `invalidated`, `all`; `action`: `set_type`, `add_label`, `add_field`, `add_assignee`, `close_issue`). Triage jog kell.
- Döntés: `POST .../suggestions/{suggestion_id}/approve` (alkalmazza, a versengő javaslatokat elveti) és `POST .../suggestions/{suggestion_id}/dismiss`.
- GraphQL: `Issue.pendingSuggestions`, mutációk `applyPendingIssueSuggestions`, `rejectPendingIssueSuggestions`.
- gh: nincs natív parancs, csak `gh api`.
