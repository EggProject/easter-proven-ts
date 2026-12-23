# Projects v2: elemek és mezők

## Tartalom

- [Mikor kell](#mikor-kell)
- [Azonosítók](#azonosítók)
- [REST](#rest)
- [GraphQL](#graphql)
- [gh lefedettség](#gh-lefedettség)

## Mikor kell

Csak ha a munkát egy GitHub Project (v2) táblán is követik. Az issue saját státusza nem projektmező: arról a státusz-referencia szól. Ha a projektben be van kapcsolva a státusz-szinkron, a projekt `Status` opciója és az issue státusza név szerint követi egymást.

## Azonosítók

- A projektet a tulajdonos (`org` vagy `username`) és a projekt **száma** azonosítja REST-en; GraphQL-ben a node id-je (`PVT_...`).
- A projektelem REST-en egész `item_id`, GraphQL-ben node id (`PVTI_...`); a kettő nem cserélhető fel.
- Mező REST-en egész `id`; single select opció és iteráció REST-en és GraphQL-ben is az opció vagy iteráció **id-je** (például `f75ad846`), nem a neve.

## REST

Szervezeti projekt (személyes projektnél `/users/{username}/projectsV2/...` ugyanígy):

| Művelet | Hívás |
|---|---|
| Projektek | `GET /orgs/{org}/projectsV2`, `GET /orgs/{org}/projectsV2/{project_number}` |
| Mezők | `GET /orgs/{org}/projectsV2/{project_number}/fields`, `GET .../fields/{field_id}`, `POST .../fields` |
| Elemek | `GET /orgs/{org}/projectsV2/{project_number}/items` (`q` szűrő, `fields` = mező-id lista; nélküle csak a cím jön) |
| Elem hozzáadása | `POST .../items`, törzs: `type` (`Issue` vagy `PullRequest`) és `id`, vagy `owner`, `repo`, `number` |
| Mezőérték írása | `PATCH .../items/{item_id}`, törzs: `fields: [{id, value}]`; `value: null` üríti |
| Elem törlése | `DELETE .../items/{item_id}` |
| Nézet elemei | `GET .../views/{view_number}/items` |

```bash
gh api orgs/ORG/projectsV2/PROJECT_NUMBER/fields \
  --jq '[.[] | {id, name, data_type, options: [.options[]? | {id, name: (.name.raw // .name)}]}]'

gh api orgs/ORG/projectsV2/PROJECT_NUMBER/items -f type=Issue -f owner=OWNER -f repo=REPO -F number=N

gh api -X PATCH orgs/ORG/projectsV2/PROJECT_NUMBER/items/ITEM_ID --input - <<'JSON'
{"fields": [{"id": STATUS_FIELD_ID, "value": "OPTION_ID"}]}
JSON
```

Jogosultság: classic tokennél `project` scope (csak olvasáshoz `read:project`); fine-grained tokennél "Projects" organization permission. Olyan elem, amelyhez nincs látási jog, `REDACTED` típussal jön.

## GraphQL

- Elem hozzáadása: `addProjectV2ItemById(input:{projectId, contentId})`, payload: `item`.
- Mezőérték: `updateProjectV2ItemFieldValue(input:{projectId, itemId, fieldId, value:{text | number | date | singleSelectOptionId | iterationId | multiSelectOptionIds}})`, payload: `projectV2Item`. Ürítés: `clearProjectV2ItemFieldValue`.
- Továbbiak: `deleteProjectV2Item`, `archiveProjectV2Item`, `unarchiveProjectV2Item`, `updateProjectV2ItemPosition`, `addProjectV2DraftIssue`, `convertProjectV2DraftIssueItemToIssue`.
- Az issue projektelemei: `Issue.projectItems`.

```bash
gh api graphql -f query='
mutation($project: ID!, $item: ID!, $field: ID!, $option: String!) {
  updateProjectV2ItemFieldValue(input: {projectId: $project, itemId: $item, fieldId: $field, value: {singleSelectOptionId: $option}}) {
    projectV2Item { id }
  }
}' -f project=PROJECT_NODE_ID -f item=ITEM_NODE_ID -f field=FIELD_NODE_ID -f option=OPTION_ID
```

## gh lefedettség

Natív: `gh project item-add`, `item-edit`, `item-list`, `item-delete`, `item-archive`, `field-list`, `field-create` és társai, valamint `gh issue create --project`, `gh issue edit --add-project --remove-project` (projektcím szerint), `gh issue view --json projectItems`. Mindegyikhez `project` scope kell: `gh auth refresh -s project`. A REST elem- és mező-végpontokra nincs szükség, ha a `gh project` parancs elég.
