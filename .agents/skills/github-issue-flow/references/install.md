# Telepítés: a beállítások és a parancsok

## Tartalom

- [A beállítások](#a-beállítások)
- [Előfeltétel: gh és token](#előfeltétel-gh-és-token)
- [Telepítés a szkripttel](#telepítés-a-szkripttel)
- [A szkript lépései nyers parancsokkal](#a-szkript-lépései-nyers-parancsokkal)
- [Szervezeti és felhasználói Project](#szervezeti-és-felhasználói-project)
- [Kézi lépések a webes felületen](#kézi-lépések-a-webes-felületen)

## A beállítások

Amit a GitHub alapból ad, azt a szkript nem hozza létre, csak a `verify` ellenőrzi:

| Mi | Érték | Honnan |
|---|---|---|
| Issue típusok | Bug, Feature, Task | a GitHub alap típusai, minden szervezetben és felhasználói fiókban |
| Issue mezők | Priority, Effort | a GitHub beépített mezői |
| Natív issue-státusz | Draft, Backlog, Todo, In progress, In review, Done, Not planned, Duplicate | public preview; a Draftból ember állítja tovább, vagy ágens a user kérésére, a többit a GitHub az ember hozzárendelésekor és linkelt PR-nél magától lépteti |

Labelek, amelyeket a szkript létrehoz, vagy a színüket és leírásukat helyreállítja:

| Label | Szín | Leírás |
|---|---|---|
| `needs-human` | `c8371e` | Az ágens elakadt, emberre vár |
| `area/<név>` (legalább 2, felső határ nincs, a `--area` adja) | `5b6b7a` | nincs |

Hogy az ágens felveheti-e az issue-t, azt a státusz mondja meg, ezért más jelző label nincs. Régi labelek, amelyeket a típus és a státusz vált ki: `bug`, `enhancement`, `duplicate`, `invalid`, `wontfix`, `question`. A törlésük a telepítés része: a szkript előbb labelenként kiírja az issue-kat (nyitott és lezárt), amelyeken rajta van, próbafutásban is, és csak `--apply` mellett töröl. A `good first issue` és a `help wanted` marad.

Milestone: kiadás vagy nagyobb cél, bármilyen névvel; az első a `--milestone` értéke, alapból `v0.1`. A leírásába egy mondat kerül arról, mit tud majd a kiadás: ezt a `--milestone-description` adja. Új milestone-hoz kötelező: nélküle (vagy üres értékkel) a szkript semmit nem ír, és 2-vel kilép. Meglévő milestone-hoz nem nyúl.

Project: egy darab, a címe a `--project-title` értéke, alapból a repó neve. A Status mező opciói pontosan ebben a sorrendben: Draft, Backlog, Todo, In progress, In review, Done. A repó linkelve, a státusz-szinkron és az Auto-add workflow bekapcsolva. Az Auto-add a már meglévő issue-kat nem veszi fel, ezért a Board üres marad, amíg issue nem jön létre vagy nem változik. A meglévő nyitott issue-kat a `--add-existing` kapcsoló teszi be (lásd lent).

Nézetek, amelyeket a szkript létrehoz, ha nincs ilyen nevű nézet:

| Nézet | Elrendezés | Szűrő | Mire való |
|---|---|---|---|
| Board | Board, oszlopok a Status szerint | nincs | napi kép: mi hol tart |
| Agent-ready | Table | `status:Backlog,Todo no:assignee` | amit ágens felvehet (a Projectbe került issue-k közül) |
| Rád vár | Table | `label:needs-human` | ahol az ágens elakadt |
| Táblázat | Table, milestone-onként csoportosítva | nincs | minden issue egy listában, kiadásonként; látszó mezők: Title, Status, Labels, Linked pull requests, Milestone |
| Milestone-kanban | Board, oszlopok a Status szerint, sávok milestone-onként | nincs | kártyás tábla milestone-onként külön sávban; látszó mezők: Title, Assignees, Status, Linked pull requests, Sub-issues progress |

A nézet szűrőjében a vessző VAGY-ot jelent ugyanazon a mezőn, a szóköz ÉS-t a mezők között; a `no:assignee` a senkihez nem rendelt elemeket mutatja. The column In review of the Board shows the work that waits for the CI or the merge; work under review is still a draft and stands in In progress. A Táblázat és a Milestone-kanban látszó mezőit (`visible_fields`), csoportosító mezőjét (`group_by`) és oszlopmezőjét (`vertical_group_by`) a szkript a Project REST mezőlistájából kiolvasott egész azonosítókkal küldi. Egy Project, öt nézet: ha a szkript most hozta létre a Projectet, az öt nézet létrehozása után törli a GitHub által adott alapnézetet (GraphQL `deleteProjectV2View`; nézetet törlő REST-végpont nincs). Meglévő Project nézetéhez nem nyúl, mert azt valaki használhatja: ha az ötön kívül más nézet is van, `megmarad:` sort ír, és a verify hibának jelzi.

## Előfeltétel: gh és token

```bash
gh --version
gh auth status
```

A `gh` legalább 2.79.0-s legyen: a `queue` keresései advanced searchcsel futnak, és a `gh issue list --search` ettől a verziótól keres így. A szkript a verziót nem ellenőrzi.

A kimenetben a `Token scopes:` sorban legyen `project` (a `gh project` parancsokhoz és a Projects REST-végpontokhoz) és privát repónál `repo`. Ha a `project` hiányzik:

```bash
gh auth refresh -s project
```

A Project tulajdonosa és a repó tulajdonosa egyezzen (kis- és nagybetűtől függetlenül), mert a `gh project link` más tulajdonosnál hibát ad, és a státusz-szinkron is csak azonos tulajdonosnál működik: a szkript különböző tulajdonosnál 2-es kóddal kilép.

## Telepítés a szkripttel

Próbafutás (alapértelmezés, semmit nem ír, csak olvas):

```bash
node scripts/github-issue-flow.mjs install --repo OWNER/REPO --project-owner OWNER --area evals,prompts --milestone-description 'Az eval lefut.'
```

Kimenet egy repón, ahol csak a `bug` label van meg (két issue-n), és még nincs milestone és Project:

```text
Próbafutás: semmit nem ír, csak kiírja a parancsokat. Futtatás: --apply.
terv: gh label create needs-human --repo o/r --color c8371e --description 'Az ágens elakadt, emberre vár'
terv: gh label create area/evals --repo o/r --color 5b6b7a
terv: gh label create area/prompts --repo o/r --color 5b6b7a
régi label: bug, 2 issue-n van rajta (nyitott és lezárt); a törlés mindegyikről leveszi:
  #2 OPEN Az issue címe
  #8 CLOSED Egy lezárt issue
terv: gh label delete bug --repo o/r --yes
terv: gh api -X POST repos/o/r/milestones -f title=v0.1 -f 'description=Az eval lefut.'
terv: gh project create --owner o --title r --format json
terv: gh project link '<SZÁM>' --owner o --repo o/r
terv: a Status opciók beállítása: Draft, Backlog, Todo, In progress, In review, Done (a project létrehozása után, gh api graphql --input -, updateProjectV2Field)
terv: a nézetek létrehozása: Board, Agent-ready, Rád vár, Táblázat, Milestone-kanban (a project létrehozása után, gh api -X POST .../projectsV2/<SZÁM>/views --input -)
terv: a GitHub által adott alapnézet törlése a nézetek létrehozása után (gh api graphql --input -, deleteProjectV2View)

Kézi lépések a webes felületen (a script ezeket nem végzi el):
1. Státusz-szinkron: ...
```

Kimenet, ha a Project (#3) már megvan, de nincs linkelve, a Status opciói az új Project alapjai, és nincs nézete az öt közül:

```text
ok: "r" project megvan (#3)
terv: gh project link 3 --owner o --repo o/r
terv: gh api graphql --input - <<< '{"query":"mutation($field: ID!, ...","variables":{"field":"PVTSSF_1","options":[...]}}'
terv: gh api -X POST orgs/o/projectsV2/3/views --input - <<< '{"name":"Board","layout":"board","vertical_group_by":[102]}'
terv: gh api -X POST orgs/o/projectsV2/3/views --input - <<< '{"name":"Agent-ready","layout":"table","filter":"status:Backlog,Todo no:assignee"}'
terv: gh api -X POST orgs/o/projectsV2/3/views --input - <<< '{"name":"Rád vár","layout":"table","filter":"label:needs-human"}'
terv: gh api -X POST orgs/o/projectsV2/3/views --input - <<< '{"name":"Táblázat","layout":"table","visible_fields":[101,102,104,105,106],"group_by":[106]}'
terv: gh api -X POST orgs/o/projectsV2/3/views --input - <<< '{"name":"Milestone-kanban","layout":"board","visible_fields":[101,103,102,105,107],"group_by":[106],"vertical_group_by":[102]}'
```

- `terv:` sor: ezt futtatná; a `<<<` után a kérés JSON-törzse áll, ahogy a szabványos bemenetre megy. `ok:` sor: már rendben van, nem nyúl hozzá. Ha a Project még nincs meg, a link, a Status, a nézetek és az alapnézet törlésének parancsa a létrehozás után dől el, ezért a próbafutás csak jelzi őket. `figyelmeztetés:` sor: egy lista elérte a korlátját (például 1000 label), ezért lehet, hogy nem teljes.
- A szkript előbb minden olvasást és ellenőrzést lefuttat (labelek, a régi labelek issue-i, milestone-ok, Projectek, a Project Status mezője, nézetei és mezői), és csak utána ír. Ha egy ellenőrzés elbukik, semmit nem ír. Kivétel az új Project: a Status mezőjét és a nézeteit csak a létrehozás után lehet kiolvasni.
- Futtatás: ugyanaz a parancs `--apply` kapcsolóval; a sorok `fut:` előtaggal jelennek meg. Újrafuttatható: ami megvan, azt nem hozza létre újra. A nézetet név szerint keresi (pontos írásmóddal), és meglévő nézetet nem módosít.
- Régi labelek: minden régi labelhez kiírja az issue-kat, amelyeken rajta van (`#szám ÁLLAPOT`, nyitottak és lezártak), és csak utána töröl, a labelt a repóban talált írásmóddal, csak `--apply` mellett.
- Kilépési kód: 0 rendben; 1 a gh hibát adott (a gh hibaüzenete a stderr-en), egy ellenőrzés elbukott (a Status mezőben más vagy kétszer szereplő opció van, a cím egy lezárt projecté, két nyitott project ugyanazzal a címmel), vagy váratlan hiba történt (`hiba: váratlan hiba:` a stderr-en); 2 használati hiba (például kétszer szereplő `--area` név, vagy új milestone `--milestone-description` nélkül).

**Meglévő issue-k: `--add-existing`.** Az install előtt (a próbafutás előtt is) az ágens megkérdezi a usert, hogy a repó minden nyitott issue-ja (a Draftok is, a lezártak nem) bekerüljön-e a Projectbe. Ha igen, a parancs `--add-existing` kapcsolót is kap, és az install a nézetek után, a kézi lépések előtt ugyanazt végzi, mint az `add-existing` parancs ([manage.md](manage.md#meglévő-issue-k-a-projectbe-add-existing)): kiolvassa a Project elemeit és a nyitott issue-kat, a már bent lévőre `ok:` sort ír, a többit `gh project item-add` hívással beteszi, és a végén kiírja a darabszámokat. Meglévő Projectnél az olvasás a többi olvasással együtt, az első írás előtt fut. Új Projectnél a próbafutás egyetlen sort ír, mert a Project száma csak a létrehozás után ismert:

```text
terv: a repó nyitott issue-inak hozzáadása a nézetek után (a project létrehozása után, gh project item-add '<SZÁM>' --owner o --url '<ISSUE_URL>')
```

`--add-existing` nélkül az install nem olvassa a Project elemeit, és issue-t nem tesz be.

További kapcsolók: `--project-title T`, `--milestone v0.2`. A teljes súgó: `node scripts/github-issue-flow.mjs install --help`.

## A szkript lépései nyers parancsokkal

A szkript ezeket a parancsokat futtatja. Az olvasók mindig futnak, mind az első írás előtt; az írók csak `--apply` mellett.

1. Labelek kiolvasása, legfeljebb 1000 (ha 1000 jön, `figyelmeztetés:` sor). Kimenet: JSON tömb, elemenként `name`, `color` (hex, `#` nélkül), `description`.

   ```bash
   gh label list --repo OWNER/REPO --json name,color,description --limit 1000
   ```

2. Hiányzó label létrehozása, eltérő színű vagy leírású label javítása. Az area-labelnél a `--description` elmarad, és a meglévő leírás nem számít eltérésnek.

   ```bash
   gh label create needs-human --repo OWNER/REPO --color c8371e --description 'Az ágens elakadt, emberre vár'
   gh label edit needs-human --repo OWNER/REPO --color c8371e --description 'Az ágens elakadt, emberre vár'
   gh label create area/evals --repo OWNER/REPO --color 5b6b7a
   ```

3. Régi label: az issue-k, amelyeken rajta van (nyitott és lezárt, legfeljebb 1000; JSON tömb, elemenként `number`, `title`, `state`), majd a törlés (csak `--apply`). A label neve a repóban talált írásmód (például `Bug`).

   ```bash
   gh issue list --repo OWNER/REPO --label bug --state all --json number,state --limit 1000
   gh label delete bug --repo OWNER/REPO --yes
   ```

4. Milestone: kiolvasás minden oldalról (oldalanként egy JSON tömb egy külső tömbben, elemenként többek közt `number`, `title`, `state`, `description`), és ha nincs ilyen című, létrehozás a `--milestone-description` értékével.

   ```bash
   gh api --paginate --slurp 'repos/OWNER/REPO/milestones?state=all&per_page=100'
   gh api -X POST repos/OWNER/REPO/milestones -f title=v0.1 -f description='Egy mondat arról, mit tud majd a kiadás.'
   ```

5. Project keresése cím szerint a nyitott és a lezárt projectek közt (a `gh project list` a lezártakat csak `--closed` kapcsolóval mutatja, és a lezárt Project is foglalja a címet), és ha nincs, létrehozás. A lista kimenete `{"projects":[{"number":...,"title":...,"id":"PVT_...","closed":false,"owner":{"type":"Organization","login":"..."}}],"totalCount":...}`, a létrehozásé egy ugyanilyen project. Ha a cím egy lezárt projecté, vagy két nyitott project viseli, a szkript írás nélkül megáll.

   ```bash
   gh project list --owner OWNER --closed --format json --limit 1000
   gh project create --owner OWNER --title TITLE --format json
   ```

6. A Project linkelt repói, Status mezője, nézetei és workflow-i. A kimenet `data.node.repositories.nodes[].nameWithOwner`, `data.node.field.options[]` (`id`, `name`, `color`, `description`), `data.node.views.nodes[]` (`id`, `name`, `layout`, `filter`, `verticalGroupByFields.nodes[].name`, `groupByFields.nodes[].name`, `fields.nodes[].name`) és `data.node.workflows.nodes[]` (`name`, `enabled`). Ha egy lista eléri a `first:` korlátját, `figyelmeztetés:` sor jön.

   ```bash
   gh api graphql -f query='query($id: ID!) { node(id: $id) { ... on ProjectV2 { number title repositories(first: 100) { nodes { nameWithOwner } } field(name: "Status") { ... on ProjectV2SingleSelectField { id name options { id name color description } } } views(first: 50) { nodes { id name layout filter verticalGroupByFields(first: 5) { nodes { ... on ProjectV2FieldCommon { name } } } groupByFields(first: 5) { nodes { ... on ProjectV2FieldCommon { name } } } fields(first: 50) { nodes { ... on ProjectV2FieldCommon { name } } } } } workflows(first: 50) { nodes { name enabled } } } } }' -f id=PROJECT_NODE_ID
   ```

7. Repó linkelése, ha a 6. lépés listájában nincs benne.

   ```bash
   gh project link N --owner OWNER --repo OWNER/REPO
   ```

8. A Status opciók beállítása, ha nem pontosan a hat név áll ott a sorrendben. A meglévő, névben egyező opció `id`-je megy vissza (így a rajta álló elemek értéke megmarad), az új opció `id` nélkül. A mutáció változókkal megy, a JSON-törzs a szabványos bemeneten:

   ```bash
   gh api graphql --input - <<'JSON'
   {"query": "mutation($field: ID!, $options: [ProjectV2SingleSelectFieldOptionInput!]) { updateProjectV2Field(input: {fieldId: $field, singleSelectOptions: $options}) { projectV2Field { ... on ProjectV2SingleSelectField { options { name } } } } }",
    "variables": {"field": "PVTSSF_...", "options": [
      {"name": "Draft", "color": "GRAY", "description": ""},
      {"name": "Backlog", "color": "GRAY", "description": ""},
      {"id": "TODO_OPTION_ID", "name": "Todo", "color": "GREEN", "description": ""},
      {"id": "IN_PROGRESS_OPTION_ID", "name": "In progress", "color": "YELLOW", "description": ""},
      {"name": "In review", "color": "PURPLE", "description": ""},
      {"id": "DONE_OPTION_ID", "name": "Done", "color": "PURPLE", "description": ""}]}}
   JSON
   ```

   A `color` értéke a `ProjectV2SingleSelectFieldOptionColor` enum egyike (GRAY, BLUE, GREEN, YELLOW, ORANGE, RED, PINK, PURPLE); egyező opciónál a meglévő színe marad, az új opció színét a szkript választja. Írás előtt a szkript ellenőrzi, hogy minden meglévő opció `id`-je a küldött listában van; ha nincs (más nevű opció, vagy egy név kétszer, például `In progress` és `in progress`), semmit nem ír, és kiírja, melyik az: arról ember dönt, vagy az ágens a user kérésére, mert az opció törlésével a rajta álló elemek Status értéke elvész.

9. Ha egy mezőt használó nézet hiányzik (Board, Táblázat, Milestone-kanban), a nézetek mezőinek egész REST-azonosítója: a mezőlista elemenként `id` (egész), `name`, `data_type`. A szkript minden mezőt név és típus szerint vesz: `Title` (`title`), `Assignees` (`assignees`), `Status` (`single_select`), `Labels` (`labels`), `Linked pull requests` (`linked_pull_requests`), `Milestone` (`milestone`), `Sub-issues progress` (`sub_issues_progress`). Ha egy hiányzik, semmit nem ír, és 1-gyel kilép.

   ```bash
   gh api --paginate --slurp orgs/OWNER/projectsV2/N/fields
   ```

10. A hiányzó nézetek létrehozása REST-en, mert a GraphQL `createProjectV2View` szűrőt, board-oszlopmezőt, csoportosítást és látszó mezőket nem fogad, nézetenként egy hívás (felhasználói Projectnél az útvonal a következő szakasz szerint):

    ```bash
    gh api -X POST orgs/OWNER/projectsV2/N/views --input - <<< '{"name":"Board","layout":"board","vertical_group_by":[STATUS_FIELD_ID]}'
    gh api -X POST orgs/OWNER/projectsV2/N/views --input - <<< '{"name":"Agent-ready","layout":"table","filter":"status:Backlog,Todo no:assignee"}'
    gh api -X POST orgs/OWNER/projectsV2/N/views --input - <<< '{"name":"Rád vár","layout":"table","filter":"label:needs-human"}'
    gh api -X POST orgs/OWNER/projectsV2/N/views --input - <<< '{"name":"Táblázat","layout":"table","visible_fields":[TITLE_ID,STATUS_FIELD_ID,LABELS_ID,LINKED_PRS_ID,MILESTONE_ID],"group_by":[MILESTONE_ID]}'
    gh api -X POST orgs/OWNER/projectsV2/N/views --input - <<< '{"name":"Milestone-kanban","layout":"board","visible_fields":[TITLE_ID,ASSIGNEES_ID,STATUS_FIELD_ID,LINKED_PRS_ID,SUB_ISSUES_ID],"group_by":[MILESTONE_ID],"vertical_group_by":[STATUS_FIELD_ID]}'
    ```

    A `group_by` és a `vertical_group_by` egy mezőt fogad; a Title, a Linked pull requests és a Sub-issues progress szerint nem lehet csoportosítani, ezért ezek csak látszó mezők.

11. Csak az ebben a futásban létrehozott Projectnél: az ötön kívüli nézetek (a GitHub által adott alapnézet) törlése, nézetenként egy hívás, a 6. lépés `views.nodes[].id` értékével:

    ```bash
    gh api graphql --input - <<'JSON'
    {"query": "mutation($view: ID!) { deleteProjectV2View(input: {viewId: $view}) { projectV2View { name } } }", "variables": {"view": "PVTV_..."}}
    JSON
    ```

12. Csak `--add-existing` mellett: a Project elemei (legfeljebb 50 000), a nyitott issue-k minden oldalról, és minden hiányzó issue hozzáadása az issue `html_url` értékével. Meglévő Projectnél a két olvasás az első írás előtt fut, új Projectnél a 11. lépés után.

    ```bash
    gh project item-list N --owner OWNER --format json --limit 50000 --jq '[.items[] | {type: .content.type, url: .content.url}]'
    gh api --paginate 'repos/OWNER/REPO/issues?state=open&per_page=100' --jq '.[] | {number, title, html_url, pull_request: (.pull_request != null), status: .status.name, milestone: .milestone.title, labels: [(.labels // [])[] | if type == "string" then . else .name end], assignees: [(.assignees // [])[].login]}'
    gh project item-add N --owner OWNER --url https://github.com/OWNER/REPO/issues/5
    ```

## Szervezeti és felhasználói Project

A szkript a tulajdonos típusát a `gh project list` vagy `gh project create` kimenetének `owner.type` mezőjéből veszi (`Organization` vagy `User`).

| Hívás | Szervezeti Project | Felhasználói Project |
|---|---|---|
| Mezőlista | `GET orgs/ORG/projectsV2/N/fields` | `GET users/LOGIN/projectsV2/N/fields` |
| Nézet létrehozása | `POST orgs/ORG/projectsV2/N/views` | `POST users/USER_ID/projectsV2/N/views` |

A felhasználói nézet-végpont a felhasználó azonosítóját kéri, a szkript ezt olvassa ki (egy egész számot ír ki):

```bash
gh api users/LOGIN --jq .id
```

A `gh project` parancsok és a GraphQL-hívások mindkét típusnál ugyanazok.

## Kézi lépések a webes felületen

Ezeket a szkript nem végzi el, mert nincs rájuk API; a telepítés végén kiírja őket.

1. **Státusz-szinkron.** A Projectben jobb felül a menü, **Workflows**, a bal oldali sávban a „Statuses” alatt **Sync with issue status**, majd a jobb oldali kapcsoló bekapcsolása. Alapból ki van kapcsolva, és bekapcsolás nélkül a Project Status oszlopa nem követi az issue saját státuszát.
2. **Auto-add.** A Projectben jobb felül a menü, **Workflows**, a „Default workflows” listában **Auto-add to project**, jobb felül **Edit**, a „Filters” alatt a repó kiválasztása, mellé a szűrő: `is:issue`, végül **Save and turn on workflow**. A meglévő issue-kat nem veszi fel. GitHub Free csomagban egy Auto-add workflow lehet.
