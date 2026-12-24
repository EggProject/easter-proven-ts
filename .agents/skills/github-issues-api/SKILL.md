---
name: github-issues-api
description: >-
  GitHub issue-k pontos olvasása és módosítása REST és GraphQL API-n, főleg az új tervezési funkciókkal, amelyeket a
  gh issue parancs nem fed le: natív issue-státusz (planning status), issue fields és értékeik, Relates to kapcsolat,
  sub-issue sorrend, issue suggestions, szervezeti issue típusok és mezők, Projects v2 elemek és mezők, webhookok.
  Funkciónként megmondja, hol elég a gh issue, és hol kell gh api. Akkor töltsd be, ha egy issue státuszát,
  függőségét, sub-issue-ját, kapcsolatát, típusát, mezőértékét vagy projektelemét kell olvasni vagy állítani
  („állítsd In progressre”, „blocked by”, „sub-issue”, „issue field”, „Priority mező”, „issue type”,
  „projektmező”, „planning status”, „setIssueStatus”, „gh issue view nem mutatja a státuszt”).
---
# GitHub issue-k REST és GraphQL API-n

## Mikor használd

- Egy issue tervezési állapotát kell kiolvasni vagy állítani: státusz, függőség, szülő és sub-issue, Relates to, típus, issue field érték, projektelem.
- A `gh issue` nem mutat vagy nem állít valamit, amit a GitHub felülete igen.
- Szervezeti issue típust vagy issue fieldet kell listázni vagy kezelni.
- Webhookot vagy workflow-triggert kell választani ezekre a változásokra.

## Eljárás

```mermaid
flowchart TD
    A["A funkció sora a lefedettségi táblázatban"] --> B{"Van natív gh flag vagy --json mező?"}
    B -->|igen| C["gh issue / gh project"]
    B -->|nem| D{"Node id kell, vagy csak GraphQL-ben van?"}
    D -->|nem| E["gh api REST"]
    D -->|igen| F["gh api graphql"]
    C --> G["Visszaolvasás: scripts/issue-snapshot.sh"]
    E --> G
    F --> G
    G --> H{"Az elvárt állapot látszik?"}
    H -->|nem| I["Hibaszöveg és a referencia Buktatói, jogosultság, azonosító"]
    I --> B
    H -->|igen| J(["Kész"])
```

1. Keresd meg a funkciót a lefedettségi táblázatban, és nyisd meg a hozzá tartozó referenciát. A gh-oszlop a gh 2.107.0 súgója alapján áll; a típus-, sub-issue- és függőség-flagek a gh 2.94.0-ban jelentek meg, régebbi gh-n azok is csak `gh api`-val mennek (`gh --version`).

   | Funkció | gh natív? | REST | GraphQL | Részletek |
   |---|---|---|---|---|
   | Natív issue-státusz | szűrés igen (`--search 'status:"In progress"'`), kiolvasás és írás nem | `PATCH .../issues/{n}` `status` | `setIssueStatus` | [references/status.md](references/status.md) |
   | Választható státuszok | nem | `GET .../planning-statuses` | `planningStatuses` | [references/status.md](references/status.md) |
   | Blocked by és blocking | igen | `.../dependencies/blocked_by`, `.../dependencies/blocking` | `addBlockedBy`, `removeBlockedBy` | [references/relationships.md](references/relationships.md) |
   | Szülő és sub-issue hozzáadás, eltávolítás | igen | `.../sub_issues`, `.../sub_issue`, `.../parent` | `addSubIssue`, `removeSubIssue` | [references/relationships.md](references/relationships.md) |
   | Sub-issue sorrend | nem | `PATCH .../sub_issues/priority` | `reprioritizeSubIssue` | [references/relationships.md](references/relationships.md) |
   | Relates to | nem | `.../relates_to` | `addRelatesTo`, `removeRelatesTo` | [references/relationships.md](references/relationships.md) |
   | Típus egy issue-n | igen | `PATCH .../issues/{n}` `type` | `updateIssueIssueType` | [references/fields-and-types.md](references/fields-and-types.md) |
   | Szervezeti típusok kezelése | nem | `/orgs/{org}/issue-types` | `createIssueType` és társai | [references/fields-and-types.md](references/fields-and-types.md) |
   | Issue field értékek | nem | `.../issue-field-values` | `setIssueFieldValue` | [references/fields-and-types.md](references/fields-and-types.md) |
   | Szervezeti issue fields | nem | `/orgs/{org}/issue-fields` | `createIssueField` és társai | [references/fields-and-types.md](references/fields-and-types.md) |
   | Issue suggestions | nem | `.../suggestions` | `applyPendingIssueSuggestions` | [references/fields-and-types.md](references/fields-and-types.md) |
   | Projects v2 elem és mező | igen (`gh project`) | `/orgs/{org}/projectsV2/...` | `updateProjectV2ItemFieldValue` | [references/projects-v2.md](references/projects-v2.md) |
   | Webhook, workflow-trigger | nem értelmezett | | | [references/webhooks.md](references/webhooks.md) |

   A `...` rövidítés: `/repos/{owner}/{repo}`.

2. Szerezd be a hívás azonosítóit. Három különböző azonosító van, és nem cserélhetők fel:

   ```bash
   gh api repos/OWNER/REPO/issues/N --jq '{number, id, node_id}'
   ```

   - `number`: az URL-ben és a `gh issue` parancsokban.
   - `id` (egész): a REST-törzsek `issue_id`, `sub_issue_id`, `duplicate_issue_id` mezőiben.
   - `node_id` (`I_kw...`): a GraphQL-mutációkban.

3. Küldd el a hívást a közös szabályok szerint:
   - `-F` típusos értéket küld (egész, `true`, `false`, `null`), `-f` stringet. Egész id-t mindig `-F`-fel küldesz.
   - Tömböt és objektumot JSON-törzzsel: `gh api -X PUT ... --input - <<'JSON'`.
   - A `gh api` alapból `X-GitHub-Api-Version: 2022-11-28` fejlécet küld; fejléc nélkül is ez az alapértelmezés. Az itt leírt végpontok mindkét támogatott verzióban (2022-11-28 és 2026-03-10) megvannak. A 2026-03-10 többek közt az elavult egyes számú `assignee` mezőt kiveszi az issue-válaszból; ha ezt a verziót kéred: `-H 'X-GitHub-Api-Version: 2026-03-10'`.
   - Preview `Accept`-fejléc és `GraphQL-Features` fejléc egyik funkcióhoz sem kell.
   - Token: classic tokennél `repo` a privát tároló issue-ihoz, `read:org` a szervezeti típusok és mezők listájához, `admin:org` a kezelésükhöz, `project` (olvasáshoz `read:project`) a Projects v2-höz. Fine-grained tokennél a referenciák nevezik meg az engedélyt.
4. Olvasd vissza az eredményt (lásd Ellenőrzés). Több írás csendben elnyelődik jogosultság híján (kezdő státusz, típus, címke, hozzárendelt, mérföldkő), ezért a 2xx válasz önmagában nem bizonyít.

## Buktatók

- **A `gh issue view --json` nem mutatja a státuszt.** A mezőlistájában nincs `status`, issue field és Relates to. Ebből nem következik, hogy az issue-nak nincs státusza: REST-en vagy GraphQL-en olvasd ki.
- **Státuszt név szerint egyeztetni törékeny.** A név változhat, és több státusz lehet egy kategóriában (In progress és In review is `started`; Draft és Backlog is `backlog`). `id` vagy `category` szerint egyeztess; az id-ket tárolónként listázd, ne írd be fixen.
- **A REST-kapcsolatok törzse az issue `id`-jét várja, nem a számát.** A `number` és az `id` két különböző érték; a szám elküldése nem azt az issue-t jelöli.
- **A sub-issue eltávolítása egyes számú útvonal:** `DELETE .../issues/{n}/sub_issue`, törzsben `sub_issue_id`. A többes számú `sub_issues` DELETE nem létezik.
- **A `GET .../parent` 404-et ad, ha nincs szülő** ("No parent issue found"), és a `gh api` ilyenkor is kiírja a hibatörzset a stdout-ra. Ez az állapot, nem hiba.
- **Only status 404 of `GET .../parent` means that the issue has no parent.** For every other failure the snapshot stops with an error that shows the reason of `gh`, and never prints a `null` parent.
- **Issue field értéknél a PUT mindent lecserél, és a POST üres tömbbel mindent töröl.** Egy mezőhöz POST egy elemmel, ürítéshez a mezőnkénti DELETE.
- **A single select érték alakja hívásonként más:** issue field REST-en az opció neve, issue field GraphQL-ben az opció node id-je, Projects v2-ben (REST és GraphQL) az opció id-je.
- **A státusz Public preview.** A `GET planning-statuses` 404-e azt jelenti, hogy a tárolóban nem elérhető; ilyenkor a `status` paramétert a szerver figyelmen kívül hagyja.
- **GraphQL-introspekció korlátja:** egy lekérdezésben a `__Type.fields` legfeljebb kétszer szerepelhet. Több típusnál típusonként külön lekérdezés kell.
- **A GraphQL `PlanningStatus.category` objektum** (`category { key name }`); mezőkijelölés nélkül a lekérdezés hibát ad.

## Ellenőrzés

Írás után futtasd a csak olvasó pillanatképet, és vesd össze az elvárt állapottal ([scripts/issue-snapshot.sh](scripts/issue-snapshot.sh), a skill mappájából):

```bash
scripts/issue-snapshot.sh OWNER/REPO N
```

A kimenet egy JSON: `status` (`id`, `name`, `category`), `type`, `parent`, `sub_issues`, `blocked_by`, `blocking`, `relates_to`, `field_values`, valamint az összesítők. Projektmezőt a [references/projects-v2.md](references/projects-v2.md) olvasó hívásával ellenőrzöl.

After a change of the script, run its test from the folder of the skill: `node --test scripts/test/` ([scripts/test/issue-snapshot.test.mjs](scripts/test/issue-snapshot.test.mjs)). It uses a fake `gh` and needs `jq`.

Az állítások forrása és ellenőrzési módja: [references/sources.md](references/sources.md).
