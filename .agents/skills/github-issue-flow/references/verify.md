# Ellenőrzés: mit néz a verify, és melyik parancs áll mögötte

## Tartalom

- [Futtatás és kimenet](#futtatás-és-kimenet)
- [Gépi ellenőrzések](#gépi-ellenőrzések)
- [Javítás](#javítás)
- [Kézi ellenőrzések](#kézi-ellenőrzések)

## Futtatás és kimenet

```bash
node scripts/github-issue-flow.mjs verify --repo OWNER/REPO --project-owner OWNER --project N
```

A `N` a Project száma (az URL végén, vagy a `gh project list --owner OWNER` első oszlopa). A verify csak olvas. Ellenőrzésenként egy sort ír:

```text
ok: issue típusok (Bug, Feature, Task)
ok: issue mezők (Priority, Effort)
ok: natív issue-státusz (Draft, Backlog, Todo, In progress, In review, Done)
ok: needs-human label (c8371e)
ok: area/ labelek (legalább 2 darab, 5b6b7a)
hiba: régi labelek törölve (bug, enhancement, duplicate, invalid, wontfix, question): megvan: bug
ok: van milestone
hiba: a milestone-ok leírása nem üres: üres a leírása: v0.1
hiba: a Project Status opciói pontosan: Draft, Backlog, Todo, In progress, In review, Done: a jelenlegi opciók: Todo, In Progress, Done
ok: a o/r repó linkelve a Projecthez
ok: Board nézet (board, szűrő nélkül, oszlopok: Status)
ok: Agent-ready nézet (table, szűrő: status:Backlog,Todo no:assignee)
hiba: Rád vár nézet (table, szűrő: label:needs-human): nincs ilyen nevű nézet
hiba: Táblázat nézet (table, szűrő nélkül, csoportok: Milestone, mezők: Title, Status, Labels, Linked pull requests, Milestone): nincs ilyen nevű nézet
hiba: nincs más nézet az öt mellett (Board, Agent-ready, Rád vár, Táblázat, Milestone-kanban): más nézet is van: View 1
hiba: CI: draft PR-re egy job sem indul (.github/workflows): ci.yml: a pull_request types listájából hiányzik a ready_for_review; ci.yml: a test jobnak nincs draftot kihagyó if: feltétele
ok: az "Auto-add to project" workflow be van kapcsolva
kézi ellenőrzés kell: Státusz-szinkron: ...
```

- `ok:` rendben. `hiba:` a kettőspont után az eltérés; ha a gh adott hibát, a gh hibaüzenete a stderr-en jön.
- `kézi ellenőrzés kell:` ezt a szkript nem nézi meg; nem számít sikernek.
- `figyelmeztetés:` egy lista elérte a korlátját (például 1000 label vagy 50 nézet), ezért lehet, hogy nem teljes; a rá épülő ellenőrzést kézzel nézed át.
- Kilépési kód: 0, ha nincs `hiba:` sor; 1, ha van, vagy váratlan hiba történt; 2 használati hibánál.

## Gépi ellenőrzések

| Ellenőrzés | Mikor ok |
|---|---|
| Issue típusok | a Bug, Feature és Task típus megvan és be van kapcsolva |
| Issue mezők | a Priority és az Effort mező megvan |
| Natív issue-státusz | a planning-statuses végpont válaszol, és benne van a Draft (a `0` `id`-jű státusz, és a neve Draft, mert a Project szinkron név szerint párosít), Backlog, Todo, In progress, In review, Done |
| `needs-human` | a label megvan, a színe `c8371e`, a leírása `Az ágens elakadt, emberre vár` |
| `area/` labelek | legalább 2 darab van (felső határ nincs), mind `5b6b7a` színű |
| Régi labelek | egyik sincs meg: `bug`, `enhancement`, `duplicate`, `invalid`, `wontfix`, `question` |
| Milestone | legalább egy milestone van, bármilyen névvel (nyitott vagy lezárt) |
| Milestone leírása | egyik milestone leírása sem üres (nyitott vagy lezárt) |
| Status opciók | a Project Status mezőjének opciói pontosan és ebben a sorrendben: Draft, Backlog, Todo, In progress, In review, Done |
| Repó-link | a repó a Project linkelt repói közt van |
| Board nézet | van `Board` nevű nézet, az elrendezése `BOARD_LAYOUT`, nincs szűrője, az oszlopmezője pontosan a `Status` |
| Agent-ready nézet | van `Agent-ready` nevű nézet, az elrendezése `TABLE_LAYOUT`, a szűrője pontosan `status:Backlog,Todo no:assignee` |
| Rád vár nézet | van `Rád vár` nevű nézet, az elrendezése `TABLE_LAYOUT`, a szűrője pontosan `label:needs-human` |
| Táblázat nézet | van `Táblázat` nevű nézet, az elrendezése `TABLE_LAYOUT`, nincs szűrője, a csoportosító mezője pontosan a `Milestone`, és látszik a Title, Status, Labels, Linked pull requests és Milestone mező |
| Milestone-kanban nézet | van `Milestone-kanban` nevű nézet, az elrendezése `BOARD_LAYOUT`, nincs szűrője, az oszlopmezője pontosan a `Status`, a csoportosító (sáv) mezője pontosan a `Milestone`, és látszik a Title, Assignees, Status, Linked pull requests és Sub-issues progress mező |
| Csak az öt nézet | a Projectben nincs más nézet az öt mellett (Board, Agent-ready, Rád vár, Táblázat, Milestone-kanban) |
| CI draftra | az alapértelmezett branch `.github/workflows` alatti minden `pull_request` vagy `pull_request_target` eseményre induló workflow-jában a `types` listában ott a `ready_for_review`, minden jobnak draftot kihagyó `if:` feltétele van, és a `cancel-in-progress: true` concurrency-csoport külön választja a draft futást ([ci.md](ci.md)); ha nincs workflow-fájl, ezt külön `ok:` sor mondja |
| Auto-add | van `Auto-add to project` nevű workflow, és be van kapcsolva (`enabled`) |

A label-, típus-, mező- és státusznevek kis- és nagybetűtől függetlenül egyeznek. A Status opcióknál, a nézet nevénél és szűrőjénél és a milestone nevénél a pontos írásmód számít.

A mögöttük álló parancsok:

1. Issue típusok és mezők, egy lekérdezésben. A kimenet `data.repository.issueTypes.nodes[]` (`name`, `isEnabled`) és `data.repository.issueFields.nodes[]` (`name`).

   ```bash
   gh api graphql -f query='query($owner: String!, $name: String!) { repository(owner: $owner, name: $name) { issueTypes(first: 50) { nodes { name isEnabled } } issueFields(first: 50) { nodes { ... on IssueFieldDate { name } ... on IssueFieldMultiSelect { name } ... on IssueFieldNumber { name } ... on IssueFieldSingleSelect { name } ... on IssueFieldText { name } } } } }' -f owner=OWNER -f name=REPO
   ```

2. Natív issue-státusz. A kimenet JSON tömb, megjelenítési sorrendben, elemenként `id` (egész), `name`, `category`. A 404 (`gh: Not Found (HTTP 404)`) azt jelenti, hogy a repóban nem elérhető az issue-státusz.

   ```bash
   gh api repos/OWNER/REPO/planning-statuses
   ```

3. Labelek, legfeljebb 1000. JSON tömb, elemenként `name`, `color`, `description`.

   ```bash
   gh label list --repo OWNER/REPO --json name,color,description --limit 1000
   ```

4. Milestone-ok, nyitottak és lezártak, minden oldalról. Oldalanként egy JSON tömb egy külső tömbben, a név a `title`, a leírás a `description` mezőben (üres string vagy `null`, ha nincs).

   ```bash
   gh api --paginate --slurp 'repos/OWNER/REPO/milestones?state=all&per_page=100'
   ```

5. A Project node id-je: a kimenet `id` mezője (`PVT_...`).

   ```bash
   gh project view N --owner OWNER --format json
   ```

6. Status opciók, linkelt repók, nézetek és workflow-k. A kimenet `data.node.field.options[].name`, `data.node.repositories.nodes[].nameWithOwner`, `data.node.views.nodes[]` (`id`, `name`, `layout`, `filter`, `verticalGroupByFields.nodes[].name`, `groupByFields.nodes[].name`, `fields.nodes[].name`) és `data.node.workflows.nodes[]` (`name`, `enabled`); ha a `field` `null`, nincs Status nevű single select mező. A státusz-szinkron nem workflow, hanem a Workflows menü „Statuses” alatti beállítása, ezért ez a lekérdezés nem mutatja: kézi ellenőrzés marad.

   ```bash
   gh api graphql -f query='query($id: ID!) { node(id: $id) { ... on ProjectV2 { number title repositories(first: 100) { nodes { nameWithOwner } } field(name: "Status") { ... on ProjectV2SingleSelectField { id name options { id name color description } } } views(first: 50) { nodes { id name layout filter verticalGroupByFields(first: 5) { nodes { ... on ProjectV2FieldCommon { name } } } groupByFields(first: 5) { nodes { ... on ProjectV2FieldCommon { name } } } fields(first: 50) { nodes { ... on ProjectV2FieldCommon { name } } } } } workflows(first: 50) { nodes { name enabled } } } } }' -f id=PROJECT_NODE_ID
   ```

7. A CI workflow-fájlok az alapértelmezett branchen: a mappa listája (JSON tömb, elemenként `name`, `path`, `type`; 404, ha nincs `.github/workflows`), majd fájlonként a tartalom (`content` base64-ben, `encoding`; 1 MB fölött a `content` üres, az `encoding` `none`).

   ```bash
   gh api repos/OWNER/REPO/contents/.github/workflows
   gh api repos/OWNER/REPO/contents/.github/workflows/ci.yml --jq '{content, encoding}'
   ```

## Javítás

- A labelek, a milestone, a Status opciók, a repó-link és a hiányzó nézetek hibáját az `install --apply` rendbe teszi.
- Az issue típus, az issue mező és a natív státusz hibáját nem: ezek a fiók vagy a szervezet beállításai (Settings, Planning).
- A régi labeleket az `install --apply` törli; előtte labelenként kiírja az issue-kat, amelyeken rajta van.
- **Üres milestone-leírás:** az install meglévő milestone-hoz nem nyúl. A leírást REST-en adod meg (a `MILESTONE_SZÁM` a lista első oszlopa):

  ```bash
  gh api --paginate 'repos/OWNER/REPO/milestones?state=all&per_page=100' --jq '.[] | [.number, .title, .description]'
  gh api -X PATCH repos/OWNER/REPO/milestones/MILESTONE_SZÁM -f description='Egy mondat arról, mit tud majd a kiadás.'
  ```

- **Fölösleges nézet** (az ötön kívül): az install csak az általa létrehozott Projectből töröl nézetet. Meglévő Projectben a webes felületen törlöd: a nézetre váltasz, **View**, **Delete view**.
- **CI draftra:** a verify nem írja át a workflow-fájlt. Az ágens a hibát közérthetően jelzi a usernek (melyik fájl, melyik job, mi történik miatta), és felajánlja a javítást a [ci.md](ci.md#a-beállítás) beállítása szerint; a fájlt csak a user beleegyezésével írja át.
- **Kikapcsolt Auto-add:** a bekapcsolás a webes felületen megy: [install.md](install.md#kézi-lépések-a-webes-felületen).
- **Fölösleges `area/` label** (4-nél több): az install nem töröl area-labelt, mert nem tudja, melyik kell. Ember választja ki, melyik marad (vagy ágens a user kérésére), a többit kézzel törlöd; a törlés minden issue-ról leveszi, a lezártakról is:

  ```bash
  gh label delete 'area/NÉV' --repo OWNER/REPO --yes
  ```

- **Hibás nézet** (rossz elrendezés, szűrő, oszlop- vagy csoportosító mező, hiányzó látszó mező): az install meglévő nézetet nem módosít. A webes felületen javítod: a nézetre váltasz, a keresősáv melletti **View** menüben a „Layout” alatt az elrendezés, Board nézetnél **Column field**, **Status**; a csoportosítás a **View** menü **Group by** pontja, a látszó mezők a **Fields** pontja; a szűrőt a szűrősávba írod; végül **View**, **Save changes**. Ha a nézet neve mellett pont látszik, a változás nincs mentve. Rossz névnél **View**, **Rename view**, az új név beírása, majd Return. Másik út: **View**, **Delete view**, és utána az `install --apply` újra létrehozza.

## Kézi ellenőrzések

A szkript ezeket nem ellenőrzi; a Projectet a webes felületen nyitod meg (`gh project view N --owner OWNER --web`).

| Mit | Hol nézed | Mikor rendben |
|---|---|---|
| Státusz-szinkron | menü, **Workflows**, „Statuses” alatt **Sync with issue status** | a kapcsoló be van kapcsolva |
| Auto-add | menü, **Workflows**, „Default workflows” alatt **Auto-add to project** | a repó ki van választva, a szűrő `is:issue` (a bekapcsolt állapotot a verify gépileg nézi) |

A beállítás lépései: [install.md](install.md#kézi-lépések-a-webes-felületen).
