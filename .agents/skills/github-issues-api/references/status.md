# Natív issue-státusz és tervezési státuszok

## Tartalom

- [Háttér](#háttér)
- [Státuszok és kategóriák](#státuszok-és-kategóriák)
- [Olvasás](#olvasás)
- [Beállítás REST-en](#beállítás-rest-en)
- [Beállítás GraphQL-en](#beállítás-graphql-en)
- [Jogosultság](#jogosultság)
- [Automatikus státuszváltások](#automatikus-státuszváltások)
- [Szinkron a Projects v2 Status mezőjével](#szinkron-a-projects-v2-status-mezőjével)
- [Keresés](#keresés)
- [gh lefedettség](#gh-lefedettség)

## Háttér

Az issue saját státusza (planning status) független a címkéktől és a Projects v2 `Status` mezőjétől. Public preview, a mezők és a payloadok változhatnak. Ha a tároló nem használja, a `GET planning-statuses` 404-et ad, a `status` paramétert pedig a szerver figyelmen kívül hagyja.

## Státuszok és kategóriák

| Státusz | Kategória (`category`) | Issue állapota |
|---|---|---|
| Draft | `backlog` | nyitott |
| Backlog | `backlog` | nyitott |
| Todo | `planned` | nyitott |
| In progress | `started` | nyitott |
| In review | `started` | nyitott |
| Done | `completed` | lezárt, completed |
| Not planned | `not_planned` | lezárt, not planned |
| Duplicate | `duplicate` | lezárt, duplicate |

- A Draft sora élő GET-ből és a REST-leírásból jön; a súgóoldal táblázata nem sorolja fel.
- A REST `id` egész szám (élő mérés egy tárolón: Draft 0, Backlog 2, Todo 3, In progress 4, Done 5, Not planned 6, Duplicate 7, In review 8). A GraphQL-azonosító más alakú (`IS_kgAE`). Egyiket se írd be fixen: listázd a tárolón.
- Kódban `id` vagy `category` szerint egyeztess, `name` szerint soha: a név változhat, és két státusz is lehet egy kategóriában.

## Olvasás

```bash
# egy issue státusza (REST): {id, name, category} vagy null
gh api repos/OWNER/REPO/issues/N --jq '.status'

# a tárolóban választható státuszok, megjelenítési sorrendben
gh api repos/OWNER/REPO/planning-statuses

# GraphQL: a státusz és a választható státuszok node id-vel
gh api graphql -f query='
{ repository(owner:"OWNER", name:"REPO") {
    planningStatuses(first:20) { nodes { id name category { key name } } }
    issue(number:N) { id status { id name category { key name } } viewerCanSetStatus }
} }'
```

A `planningStatuses` az `Organization` típuson is megvan. GraphQL-ben a `category` objektum (`key`, `name`), nem skalár: mezőkijelölés nélkül a lekérdezés hibát ad.

## Beállítás REST-en

```bash
# munka indítása
gh api -X PATCH repos/OWNER/REPO/issues/N -f status='In progress'

# Done: a státusz egyben le is zárja az issue-t (state=closed, state_reason=completed)
gh api -X PATCH repos/OWNER/REPO/issues/N -f status=Done

# Duplicate: a duplikált issue numerikus id-je kell, nem a száma
gh api -X PATCH repos/OWNER/REPO/issues/N -f status=Duplicate -F duplicate_issue_id=ISSUE_ID

# új issue kezdő státusszal (csak Draft, Backlog, Todo, In progress vagy In review)
gh api repos/OWNER/REPO/issues -f title='...' -f body='...' -f status=Todo
```

- PATCH-nél a `status` mellett küldött `state` és `state_reason` csak a státusszal összhangban lehet. A státusz és a többi mező együtt mentődik: ha a státusz nem menthető, a többi változás is visszagörgetődik.
- A `status` nem lehet `null` vagy üres string; a felületen sem vehető le a státusz, csak cserélhető.
- Lezárt kategóriájú státusz lezárja, nyitott kategóriájú újranyitja az issue-t.
- Létrehozáskor jogosultság híján a megadott státuszt a szerver csendben eldobja, és Backlog lesz. Ezért írás után mindig visszaolvasol.

## Beállítás GraphQL-en

```bash
gh api graphql -f query='
mutation($issue: ID!, $status: ID!) {
  setIssueStatus(input: {issueId: $issue, statusId: $status}) {
    issue { number status { name } }
  }
}' -f issue=ISSUE_NODE_ID -f status=STATUS_NODE_ID
```

- A `setIssueStatus` bemenete: `issueId`, `statusId`, opcionálisan `duplicateIssueId`.
- A `createIssue` és az `updateIssue` bemenete is elfogad `statusId`-t.
- A payload mezői: `issue`, `clientMutationId`.

## Jogosultság

- Felhasználó: legalább Triage szerep a tárolón. Read szerepből örökölt egyedi szerep nem állíthat státuszt.
- GitHub App: "Issues" repository permission, write. Workflow: `GITHUB_TOKEN` `issues: write` engedéllyel.
- Fine-grained token: "Issues" repository permission (read a listázáshoz, write a PATCH-hez). Classic token: `repo` scope privát tárolóhoz.
- Lezáró vagy újranyitó státuszhoz a lezárás vagy újranyitás joga is kell. Archivált vagy zárolt tárolóban senki sem állíthat státuszt.

## Automatikus státuszváltások

A GitHub csak előre mozgat, és nyitott issue-t nem zár le, lezártat nem nyit újra.

| Esemény | Honnan | Hová |
|---|---|---|
| Nyitott draft PR linkelése vagy újranyitása | nincs státusz, Backlog, Todo | In progress |
| Ready for review PR linkelése, draft PR ready-re jelölése | nincs státusz, Backlog, Todo, In progress | In review |
| Az utolsó ready PR draftra vált, merge nélkül zárul vagy lekerül | In review | In progress |
| Személy hozzárendelése | nincs státusz, Backlog | Todo |
| Agent (például Copilot) hozzárendelése | nincs státusz, Backlog, Todo | In progress |

Linkelt PR: záró kulcsszóval hivatkozik az issue-ra, vagy a Development szekcióban van összekötve. Csak ugyanabban a tárolóban lévő vagy publikus tárolóbeli PR mozgat.

## Szinkron a Projects v2 Status mezőjével

Projektenként bekapcsolható (alapból ki van kapcsolva). Bekapcsolva az issue státusza és a projektelem `Status` opciója név szerint (kis- és nagybetű, szóköz, emoji nélkül) követi egymást, és a projekt felől mozgatás le is zárhatja vagy újranyithatja az issue-t. A projektnek az issue tárolójával azonos tulajdonosúnak kell lennie.

## Keresés

Minősítők (csak issue-ra illeszkednek): `status:"In progress"` (szóközös név idézőjelben), `category:started`, `-status:Backlog`, `has:status`, `no:status`. A kategória a kulcsával adható meg: `category:not-planned` vagy `category:not_planned`. Ismeretlen érték, idézőjel nélküli szóközös név (`status:In progress`) vagy vesszős lista (`status:Todo,Backlog`) hibát ad; több státusz bármelyikére `(status:Todo OR status:"In progress")` advanced searchben (REST: `advanced_search=true`, GraphQL: `ISSUE_ADVANCED`).

```bash
gh issue list --search 'status:"In progress"'
gh api -X GET search/issues -f q='repo:OWNER/REPO is:issue category:started' --jq .total_count
```

## gh lefedettség

Szűrni natívan lehet: `gh issue list --search 'status:"In progress"'`. Kiolvasni és írni nem: a `gh issue view --json` és a `gh issue list --json` mezőlistájában nincs `status`, a `gh issue edit` és a `gh issue create` nem kap státusz-flaget (ellenőrizve: gh 2.107.0). Olvasás és írás csak `gh api`-val (REST vagy GraphQL) megy.
