# Napi kezelés

## Tartalom

- [A szkript napi parancsai](#a-szkript-napi-parancsai)
- [Új issue Draftként](#új-issue-draftként)
- [Rendezés: típus, milestone, area label](#rendezés-típus-milestone-area-label)
- [Dependencies: what an issue waits for, and what waits for it](#dependencies-what-an-issue-waits-for-and-what-waits-for-it)
- [Sub-issue-k](#sub-issue-k)
- [Issue átadása ágensnek: ready](#issue-átadása-ágensnek-ready)
- [Vissza Draftba: draft](#vissza-draftba-draft)
- [Az ágens elakadt: needs-human](#az-ágens-elakadt-needs-human)
- [A kérdések formája](#a-kérdések-formája)
- [Az ember válaszolt: answered](#az-ember-válaszolt-answered)
- [Mit vehet fel az ágens: queue](#mit-vehet-fel-az-ágens-queue)
- [Szabad-e még az issue: free](#szabad-e-még-az-issue-free)
- [Minden nyitott issue: list](#minden-nyitott-issue-list)
- [Mi vár emberre: waiting](#mi-vár-emberre-waiting)
- [Indítás visszaolvasása: start](#indítás-visszaolvasása-start)
- [Függőségi hibák: problems](#függőségi-hibák-problems)
- [Végrehajtási gráf: graph-json, graph-html](#végrehajtási-gráf-graph-json-graph-html)
- [Issue-nkénti beállítás: settings](#issue-nkénti-beállítás-settings)
- [Helyi pid fájlok: pid, pid-delete](#helyi-pid-fájlok-pid-pid-delete)
- [Meglévő issue-k a Projectbe: add-existing](#meglévő-issue-k-a-projectbe-add-existing)
- [Egy issue státusza](#egy-issue-státusza)
- [Lezárás Not planned vagy Duplicate okkal](#lezárás-not-planned-vagy-duplicate-okkal)
- [Új milestone](#új-milestone)

## A szkript napi parancsai

| Parancs | Mit csinál | Ki futtatja |
|---|---|---|
| `ready --repo OWNER/REPO N` | Draftból Backlogra állítja az issue-t, ha a függősége meg van vizsgálva. Its section `## Kutatás` has to be filled in. | ember, vagy ágens a user kérésére |
| `draft --repo OWNER/REPO N` | Draftra állítja az issue-t | ember, vagy ágens a user kérésére |
| `needs-human --repo OWNER/REPO N` | felteszi a `needs-human` labelt | az ágens, amikor elakad, a kérdések megírása után |
| `answered --repo OWNER/REPO N` | leveszi a `needs-human` labelt | ember, vagy ágens a user kérésére, a válasz után |
| `queue --repo OWNER/REPO [--milestone NÉV]` | listázza a kört, amelyből az ágens a user kérésére munkát vesz fel, a blokkolt issue-k nélkül | ágens, vagy ember |
| `free --repo OWNER/REPO N` | felvétel előtt újra megnézi, szabad-e még az issue | ágens, vagy ember |
| `list --repo OWNER/REPO` | listázza a repó összes nyitott issue-ját, és a `needs-human` issue-knál, jött-e komment a label óta | ágens, vagy ember |
| `read --repo OWNER/REPO N` | kiírja az issue vagy PR minden szövegét, a külsősökét címkében ([outsiders.md](outsiders.md#olvasás-read)) | az ágens, ha a szövegre szüksége van |
| `waiting --repo OWNER/REPO` | listázza, mi vár emberre | ágens, vagy ember |
| `start --repo OWNER/REPO N [--branch NÉV]` | a draft PR után visszaolvassa az In progresst, ha kell, beállítja, a szülőét is | az ágens, a draft PR után |
| `problems --repo OWNER/REPO` | jelzi a függőségi hibákat (blokkolt, de elindult issue, szülő állapota) | ágens, vagy ember |
| `graph-json --repo OWNER/REPO [--draft]` | a nyitott issue-kat és a blokkolóikat egy ideiglenes JSON fájlba tölti le | az ágens, amikor HTML gráf kell, és egy függőségi él minden változása után |
| `graph-html --json FÁJL.json` | a JSON-ból elkészíti a végrehajtási gráf HTML oldalát | az ágens, amikor HTML gráf kell, és egy függőségi él minden változása után |
| `settings --repo OWNER/REPO N [--set K=V] [--unset K]` | az issue-nkénti beállítás olvasása és írása | az ágens, amikor a user más szabályt kér, vagy az issue-nak nincs függősége |
| `pid`, `pid-delete` | a helyi pid fájlok listázása, keresése és törlése | ágens, vagy ember |
| `add-existing --repo OWNER/REPO --project-owner OWNER --project N` | a repó nyitott issue-it a Projectbe teszi, ami már bent van, azt kihagyja | ágens a user kérésére, vagy ember |

Az író parancsok (`ready`, `draft`, `needs-human`, `answered`, `add-existing`, `start`, a `settings` `--set` és `--unset` mellett, `pid-delete`) `--apply` nélkül csak kiírják a `gh` parancsot (`terv:` sor), és 0-val lépnek ki. A `ready` és a `draft` előtte kiolvassa az issue státuszát, a `ready` a függőségi éleit is, és ha nincs éle, a beállításkommentjét, próbafutásban is. Az olvasó parancsok (`queue`, `free`, `list`, `read`, `waiting`, `problems`, `pid`) csak olvasnak; a `graph-json` és a `graph-html` a GitHubra nem ír, csak a saját helyi fájlját készíti el; a `settings` kapcsoló nélkül csak a helyi pid fájlt frissíti. Ha egy lista eléri a korlátját (`--limit 100`, GraphQL `first:`), a szkript `figyelmeztetés:` sort ír, mert a lista lehet, hogy nem teljes. Minden parancsnak saját súgója van: `node scripts/github-issue-flow.mjs <parancs> --help`. Kilépési kód: 0 rendben, 1 egy ellenőrzés elbukott, a gh hibát adott vagy váratlan hiba történt, 2 használati hiba.

A státuszt (Todo, In progress, In review, Done) a GitHub az ember hozzárendelésével és a kapcsolódó PR-rel magától lépteti. Az ágens senkit nem rendel az issue-hoz, mert ugyanazzal a GitHub-fiókkal dolgozik, mint a user; nála a draft PR lépteti In progressre:

| Esemény | Státusz utána |
|---|---|
| ember hozzárendelése (státusz nélkül vagy Backlogból) | Todo |
| kapcsolódó nyitott draft PR | In progress |
| kapcsolódó, reviewra kész PR, vagy a draft PR reviewra késznek jelölése | In review |
| az utolsó reviewra kész PR visszaállítása draftra, lezárása merge nélkül, vagy leválasztása | In progressbe vissza |
| a kapcsolódó PR merge-e az alapértelmezett branchre: az issue lezárul (completed) | Done |

Ezek a váltások csak előre léptetnek, és nyitott issue-t soha nem zárnak le és nem nyitnak újra.

## Új issue Draftként

Az ágens által létrehozott issue Draftként indul. A user kérésére az ágens Draft issue-t is megír, elolvas és módosít; magától Draft issue-n nem kezd dolgozni. A `gh issue create` nem kap státusz-kapcsolót, ezért REST-en hozod létre, a `status` mezővel; a kimenet az új issue száma. A `type` a típus neve (`Bug`, `Feature`, `Task`), elhagyható:

```bash
gh api repos/OWNER/REPO/issues -f title='Az issue címe' -F body=@leiras.md -f type=Task -f status=Draft --jq .number
```

A leírásba (`leiras.md`) három dolog kerül, mert ezek nélkül az issue nem jöhet ki a Draftból: a cél, az, hogy miből látszik, hogy kész, és hogy hogyan kell ellenőrizni. The section `## Kutatás` is needed too, in the form that [ready](#issue-átadása-ágensnek-ready) gives. Ha valamelyik még hiányzik, vagy kérdés van benne, az issue Draft marad.

Utána visszaolvasod; a válasz `0` legyen, a Draft státusz `id`-je (a kategóriája `backlog`, ugyanaz, mint a Backlogé, ezért a Draftot csak az `id` különbözteti meg):

```bash
gh api repos/OWNER/REPO/issues/N --jq .status.id
```

Ha nem `0` jön, az issue-t nem veszed fel. Ha a Backlog jön (`backlog` kategória, nem `0` `id`), a tokennek nincs joga státuszt adni (a szerver ilyenkor a megadott értéket figyelmen kívül hagyja, és az issue Backlogként indul); ha a repóban nincs issue-státusz, a szerver a `status` mezőt figyelmen kívül hagyja. Jog híján jelzed a usernek, hogy a státusz írásához írási jog (triage vagy push) kell. Ha a jog megvan, a user kérésére a `draft` paranccsal újra Draftra állítod. Push jog nélkül a szerver a `type` mezőt is csendben eldobja.

Ember a webes felületen hozza létre, és a Draftot választja ki, mert a felületen létrehozott új issue alapból Backlog státuszt kap.

## Rendezés: típus, milestone, area label

Aki az új issue-kat rendezi, megadja a típust, a milestone-t (név szerint) és az `area/` labelt:

```bash
gh issue edit N --repo OWNER/REPO --type Feature --milestone v0.2 --add-label area/evals
```

Ha egy munkát embernek kell elvégeznie, az ember magát rendeli hozzá az issue-hoz (`gh issue edit N --repo OWNER/REPO --add-assignee @me`); ágens ilyen issue-t nem vesz fel.

A Priority és az Effort beépített issue-mező, a Projectben oszlopként megjeleníthető. A `gh issue edit` súgójában nincs rájuk kapcsoló, és a szkript sem állítja őket.

## Dependencies: what an issue waits for, and what waits for it

Mandatory whenever an issue is created and whenever it is changed, also during the work.

```mermaid
flowchart TD
    A["1. Look for the same function or the same decision: open issues and pull requests with a shared file, issues with the same area/ label, titles of the open pull requests"] --> A2["2. Look for open issues that build on each other"]
    A2 --> B{"Does one write the same function, make the same decision, or build on the other?"}
    B -->|no| Y{"3. Does the issue have an edge that is no longer true?"}
    B -->|yes| X{"3. Does an edge remain after the exceptions?"}
    X -->|no| Y
    X -->|yes| D["3. Set the edges, also for the orders that only an edge to be removed carries, remove the edges that are no longer true, and read them back"]
    Y -->|yes| D
    Y -->|no| C(["5. The reason stands in the settings comment"])
    D --> E{"4. Does graph-html name a cycle?"}
    E -->|no| K{"Does the issue have an edge?"}
    K -->|yes| F(["Done"])
    K -->|no| C
    E -->|yes| G{"Do edges you have just set yourself lie on it?"}
    G -->|yes| H["Take them back and read why the other issues wait"]
    H --> D
    G -->|no| I["The user decides which edge goes"]
    I --> D
```

1. **The same function or the same decision.** A shared file is only one sign that shows where to look. For every file the issue is going to write, check which open issue names it and which open pull request writes it. `FILE_NAME` is the name of the file, `FILE_PATH` is its full path in the repository:

   ```bash
   gh issue list --repo OWNER/REPO --state open --limit 100 --search '"FILE_NAME" in:body' --json number --jq '.[].number'
   for pr in $(gh pr list --repo OWNER/REPO --state open --limit 100 --json number --jq '.[].number'); do
     gh api --paginate "repos/OWNER/REPO/pulls/$pr/files?per_page=100" --jq ".[] | select(.filename == \"FILE_PATH\" or .previous_filename == \"FILE_PATH\") | \"#$pr\""
   done
   ```

   The search finds only an issue whose description names the file. For the other issues with the same `area/` label, decide from their text (`list`, then `read`).

   An open pull request can also make the same decision in another file, which the search for the file does not show. List the titles of the open pull requests. For a pull request from an outsider the command prints no title, because the text of an outsider is read only with `read`:

   ```bash
   gh api --paginate 'repos/OWNER/REPO/pulls?state=open&per_page=100' --jq '.[] | "#\(.number) \(if .user.type == "User" and (.author_association | IN("OWNER", "MEMBER")) then .title else "title from an outsider" end)"'
   ```

   Read the title, the description and the changes of every one that may make the same decision, and of every one without a title, with `read`.

   For every hit, read in the texts, in the code and in the changes of the open pull request what each of the two writes there. In a file without functions, the unit is the section, the table or the setting. Two issues make the same decision when both settle how the same thing behaves, also in two different files.
2. **Work that builds on other work.** Check which open issue's result this issue waits for, and which open issue waits for the result of this one.
3. **The edges.** Set both directions, also for an order that only an edge to be removed carries, and then remove every edge that is no longer true (`--remove-blocked-by`, `--remove-blocking`). When two issues write the same function or make the same decision, the one that starts later waits. Small issues that share one pull request get no edge between each other ([work.md](work.md#az-issue-előkészítése), step 2). A shared file alone gives no edge: the two run at the same time, and only their merges come one after the other. Whichever is ready first is merged first; the other one then merges the default branch into its own branch, resolves a conflict when there is one, runs the tests that "The base branch check" of the skill `pull-requests` names, and is merged only when the CI is green on the result, because a merge without a conflict does not show that the two work correctly together.

   The other exception is a pull request that changes nothing but the agent rules of the repository, meaning its agent instruction files and everything under `.agents/`: it waits for nothing, and what it shares with other work gives no edge in either direction; after its merge, other work that follows one of the changed rules merges the default branch into its own branch at once, and the rest does it before its review or its merge.

   **An edge also carries orders that have no edge of their own,** because an issue waits for the blockers of its blockers too. When the edge goes, such an order goes with it, and no command reports that. So before you remove edges, find every pair that is ordered only through them, and look at all the edges that go together: for each removed edge, the first of a pair is the issue that waited or anything that waits for it, directly or through others, and the second is the issue it waited for or anything that this one waits for, also directly or through others. The field `blockedBy` in the `graph.json` of step 4 holds the edges. Where the first still builds on the second, writes the same function or makes the same decision, set an edge between the two before you remove the old ones.

   Then read the edges back:

   ```bash
   gh issue edit N --repo OWNER/REPO --add-blocked-by 4,9 --add-blocking 12
   gh issue view N --repo OWNER/REPO --json blockedBy,blocking --jq '{blockedBy: [.blockedBy.nodes[].number], blocking: [.blocking.nodes[].number]}'
   ```

4. **No cycle.** Each edge can be right by itself while the issues wait for each other in a circle, for example because another session has set an edge at the same time. Then none of them can start. The edges of `N` alone show only a circle of two issues (the same number on both sides), not one of three or more, and `problems` looks for neither: it prints `ok` when it finds nothing else. So after every change of an edge, build the graph with the Draft issues in it:

   ```bash
   node scripts/github-issue-flow.mjs graph-json --repo OWNER/REPO --draft
   node scripts/github-issue-flow.mjs graph-html --json /PRINTED/PATH/graph.json
   ```

   `graph-html` names a cycle in a line that begins with `körkörös függőség`. Only this line shows a cycle: the command also exits with 1 for a missing `label`, which does not matter here. Delete the folder of every path the two commands print; a `graph-html` that fails makes none. Take back only the edges you have just set yourself and that lie on the cycle, read in the other issues why they wait, and set an order that fits all of them. The user decides about every other edge of a cycle ([graph](#végrehajtási-gráf-graph-json-graph-html)).
5. **When the issue has no dependency,** also when only an exception of step 3 or the removal of its last edge leaves it without one, write that, with the reason, into its settings comment ([settings](#issue-nkénti-beállítás-settings)). When it gets an edge later, remove the line (`--unset dependencies`):

   ```bash
   node scripts/github-issue-flow.mjs settings --repo OWNER/REPO N --set 'dependencies=none, because no open issue or pull request writes the same function or makes the same decision, and none builds on it' --apply
   ```

## Sub-issue-k

Nagy munkát sub-issue-kra bontasz, ehhez nem kell külön típus. A szülő issue-hoz a már létező issue-kat szám szerint adod:

```bash
gh issue edit 100 --repo OWNER/REPO --add-sub-issue 123,124
```

A sub-issue is issue: rá is a Draft kapu vonatkozik. Ágens magától csak olyan issue-n kezd dolgozni, amely Backlog vagy Todo, és senkihez nincs rendelve; hozzárendelt issue-t nem vesz fel.

## Issue átadása ágensnek: ready

A Draft issue-t Backlogra állítja; onnantól ágens felveheti. Ha az issue nem Draft, semmit nem ír, és 1-gyel kilép (`hiba: a #N státusza Todo, nem Draft: semmi nem íródott`). Ugyanígy kilép, ha a GitHub nem adja vissza a függőségi éleit, vagy ha a függősége nincs megvizsgálva: nincs blocked by vagy blocking éle, és a beállításkommentjében sincs `dependencies` sor. It also ends with 1 when the section `## Kutatás` is not filled in: it needs one line `Keresve: <the words of the search>`, and one line `Találat:` with a link outside of the repository in it or below it, before the next line `Keresve:` or `Nem igazolt:`, or the line `Találat: nincs`. An HTML comment and a placeholder do not count, and neither does the text of an outsider: there a member of the organization writes the section into a comment. Írás után visszaolvassa a státuszt.

```bash
node scripts/github-issue-flow.mjs ready --repo OWNER/REPO N --apply
```

Nyers parancsok, sorrendben: az issue státusza (`{id, name, category}` vagy `null`; csak a státusz, a cím és a leírás nem), a függőségi élek száma (ha nincs él, utána a kommentek, a beállításkommentért), the issue for its section `## Kutatás` (and the comments, when the section is not there; no command below, because the text of an outsider would reach you without its tag), a választható státuszok (innen veszi a `backlog` kategóriájú, nem Draft státusz nevét), a módosítás, majd újra az első, és az új státusz `id`-jét hasonlítja. A többi státuszt a kategóriája alapján ismeri fel, mert a státusz neve változhat; a Draftot a `0` `id`-je alapján, mert a kategóriája (`backlog`) ugyanaz, mint a Backlogé.

```bash
gh api repos/OWNER/REPO/issues/N --jq .status
gh api repos/OWNER/REPO/issues/N --jq .issue_dependencies_summary
gh api repos/OWNER/REPO/planning-statuses
gh api -X PATCH repos/OWNER/REPO/issues/N -f status=Backlog --jq .status.name
```

## Vissza Draftba: draft

Draftra állítja az issue-t, ugyanazokkal a státuszhívásokkal, a `0` `id`-jű státusz nevével (alapból `status=Draft`). Ha már Draft, nem ír semmit. Csak nyitott issue-n ír (`backlog`, `planned` vagy `started` kategória: Backlog, Todo, In progress, In review), mert egy lezárt issue Draftra állítása a lezárás okát írná felül; lezárt (Done, Not planned, Duplicate) vagy státusz nélküli issue-n semmit nem ír, és 1-gyel kilép (`hiba: a #N státusza Done, Draftra csak nyitott issue állítható (backlog, planned, started kategória): semmi nem íródott`).

```bash
node scripts/github-issue-flow.mjs draft --repo OWNER/REPO N --apply
```

## Az ágens elakadt: needs-human

Először a kérdések kerülnek számozva egy fájlba (a formájuk: [A kérdések formája](#a-kérdések-formája)), és onnan kommentként a PR-be, vagy ha még nincs PR, az issue-ba:

```bash
gh pr comment PR --repo OWNER/REPO --body-file kerdesek.md
gh issue comment N --repo OWNER/REPO --body-file kerdesek.md
```

Csak utána teszi fel a `needs-human` labelt; az issue megjelenik a Rád vár nézetben.

```bash
node scripts/github-issue-flow.mjs needs-human --repo OWNER/REPO N --apply
```

Nyers parancs:

```bash
gh issue edit N --repo OWNER/REPO --add-label needs-human
```

A sorrend azért kötött, mert az ágens és a user ugyanazzal a fiókkal ír, így a komment szerzője nem mutatja, ki írta: a label után írt minden komment válasz, amelyet nem bot és nem külsős írt, és a `list` ebből mondja meg, jött-e válasz. Ezért amíg a `needs-human` rajta van, az ágens nem ír sem az issue-ba, sem a kapcsolódó PR-be. Újabb kérdésnél előbb `answered`, aztán a kérdés, végül újra `needs-human`, mert a már fent lévő label újbóli felrakása nem ad új `labeled` eseményt.

## A kérdések formája

A `kerdesek.md` számozott lista, kérdésenként egy döntéssel, hogy az ember szám szerint válaszolhasson:

```markdown
1. A hibás prompt fájlt kihagyja az eval, vagy hibával áll le?
2. Az üres fájl hibának számít, vagy csak figyelmeztetésnek?
```

Az ember ugyanott válaszol (ugyanabban a PR-ben vagy issue-ban), és leveszi a labelt (`answered`), vagy a user kérésére az ágens. Az ágens addig nem folytatja.

## Az ember válaszolt: answered

Leveszi a `needs-human` labelt; az ágens folytathatja. Ember futtatja a válasz után, vagy az ágens a user kérésére.

```bash
node scripts/github-issue-flow.mjs answered --repo OWNER/REPO N --apply
```

Nyers parancs:

```bash
gh issue edit N --repo OWNER/REPO --remove-label needs-human
```

## Mit vehet fel az ágens: queue

A nyitott, Backlog vagy Todo státuszú issue-k minden milestone-ból (és milestone nélkül), amelyekhez nincs senki rendelve, és amelyeknek nincs nyitott blokkolója és nyitott sub-issue-ja, szám szerint növekvő sorrendben: ebből a körből veszi fel az ágens a munkát, amikor a user kéri. Több milestone is futhat egyszerre. A `--milestone` egy milestone-ra szűkíti a listát, bármelyikre.

```bash
node scripts/github-issue-flow.mjs queue --repo OWNER/REPO [--milestone v0.2]
```

Kimenet:

```text
#4 Az issue címe https://github.com/OWNER/REPO/issues/4
#9 Egy másik issue https://github.com/OWNER/REPO/issues/9
kihagyva: #12 Egy blokkolt issue: nyitott blokkoló: #4
státusz nélküli nyitott issue: 3 (ezeket ágens nem veszi fel)
```

Ha nincs felvehető issue: `nincs felvehető issue`, `--milestone v0.2` mellett `nincs felvehető issue a v0.2 milestone-ban`. A `kihagyva:` sor a Backlog vagy Todo, de még nem indítható issue-t mutatja az okkal: nyitott blokkoló, nyitott sub-issue, 50-nél több blokkoló vagy sub-issue (ezt kézzel nézed meg), vagy külsős írta, és nincs rajta `accepted` label. Külsős issue-jának a címét a `queue`, a `list` és a `waiting` nem írja ki, mert az is az ő szövege: helyette `(külsős írta, a címét a read mutatja)` áll. A függőségeket csak akkor olvassa, ha a keresés talált issue-t; a nyers lekérdezés: [Függőségi hibák: problems](#függőségi-hibák-problems).

Legalább 2.79.0-s `gh` kell; a szkript ezt nem ellenőrzi. A keresés dokumentációja a `status:` és a `no:status` minősítőt a többi minősítő közt sorolja fel, és nem köti az advanced searchhöz: advanced search csak ahhoz kell, hogy `AND`, `OR` és zárójelek kapcsolják össze őket, amit a `queue` nem használ. A skill keresései viszont advanced searchcsel futnak, és a `gh issue list --search` a 2.79.0 óta keres így (`ISSUE_ADVANCED` keresési típus); a régi keresés viselkedése a `status:` minősítővel nincs ellenőrizve.

Nyers parancsok: a választható státuszok, státuszonként egy keresés a `backlog` és a `planned` kategóriájú státuszok valódi nevével, a `0` `id`-jű Draft nélkül (az issue-keresés nem fogad vesszős státuszlistát, és a `category:backlog` a Draftot is visszaadná, mert az is ebbe a kategóriába tartozik), és a státusz nélküli nyitott issue-k száma. A szóközt tartalmazó státusznevet idézőjelbe teszi (`status:"In progress"`), ahogy a keresés dokumentációja kéri. Ez utóbbi a `no:status` minősítővel keres, és advanced searchként (`advanced_search=true`), hogy ugyanúgy keressen, mint a két `gh issue list`.

```bash
gh api repos/OWNER/REPO/planning-statuses
gh issue list --repo OWNER/REPO --state open --json number,title,url --limit 100 --search 'status:Backlog no:assignee -label:needs-human'
gh issue list --repo OWNER/REPO --state open --json number,title,url --limit 100 --search 'status:Todo no:assignee -label:needs-human'
gh api -X GET search/issues -f q='repo:OWNER/REPO is:issue is:open no:status' -f advanced_search=true --jq .total_count
```

A keresés kihagyja a `needs-human` labelű issue-kat (`-label:needs-human`), mert azok válaszra várnak, és a `free` sem adja ki őket. A `--milestone v0.2` előbb a nyitott milestone-ok listájában keresi a nevet (`gh api --paginate --slurp 'repos/OWNER/REPO/milestones?state=open&per_page=100'`), és ha nincs ilyen, `nincs ilyen nyitott milestone: v0.2` hibával 1-gyel kilép. Különben a keresések elejére `milestone:"v0.2"` minősítőt tesz. A `gh issue list` JSON tömböt ír ki, elemenként `number`, `title`, `url`. Keresésenként legfeljebb 100 issue jön; ha 100 jön, a szkript `figyelmeztetés:` sort ír.

## Szabad-e még az issue: free

Felvétel előtt, közvetlenül a draft PR előtt fut, mert a `queue` óta az issue-hoz rendelhettek valakit, visszakerülhetett Draftba, vagy egy másik session felvehette. Csak olvas. Szabad, ha nyitott issue (nem PR), a státusza Backlog vagy Todo (`backlog` vagy `planned` kategória, nem a `0` `id`-jű Draft), bármelyik milestone-ban vagy milestone nélkül, senkihez nincs rendelve, nincs rajta `needs-human` label (a PR nélkül feltett kérdések az issue-ban várnak válaszra, és a label alatt írt komment válasznak számítana), nincs kapcsolódó nyitott PR-je, nincs nyitott blokkolója és nyitott sub-issue-ja, és ha külsős írta, rajta van az `accepted` label, és azóta sem a címe, sem a leírása nem változott. 0-val lép ki, ha szabad; 1-gyel, ha nem, és minden okot kiír. PR számán és lezárt issue-n a kapcsolódó PR-eket nem keresi, mert a GraphQL `issue(number:)` PR számára nem ad issue-t.

```bash
node scripts/github-issue-flow.mjs free --repo OWNER/REPO N
```

Kimenet:

```text
#4 szabad
#5 nem szabad: hozzá van rendelve: LOGIN; van kapcsolódó nyitott PR-je: OWNER/REPO#30
```

Nyers parancsok: az issue (`state`, `status`, `assignees`, `labels`, és a PR-eknél a `pull_request` kulcs), majd nyitott issue-nál a kapcsolódó nyitott PR-ek:

```bash
gh api repos/OWNER/REPO/issues/N
gh api graphql -f query='query($owner: String!, $name: String!, $number: Int!) { repository(owner: $owner, name: $name) { issue(number: $number) { closedByPullRequestsReferences(first: 20) { nodes { number repository { nameWithOwner } } } lastEditedAt blockedBy(first: 50) { totalCount nodes { number state } } subIssues(first: 50) { totalCount nodes { number state status { category { key } } } } } } }' -f owner=OWNER -f name=REPO -F number=N
```

## Minden nyitott issue: list

A repó összes nyitott issue-ja, minden milestone-ból, a Draft issue-k is, szám szerint növekvő sorrendben, soronként egy. Csak olvas. A `needs-human` issue-k sorának végén áll, jött-e saját (nem bot és nem külsős) komment a label utolsó felrakása óta az issue-n vagy a kapcsolódó nyitott PR-en (issue-komment, beküldött review kommentje és beküldött review). Más tulajdonos repójában lévő PR nem számít, mert ott az `author_association` annak a tulajdonosnak a tagjait jelöli.

```bash
node scripts/github-issue-flow.mjs list --repo OWNER/REPO
```

Kimenet (`#szám | státusz | milestone | labelek | hozzárendeltek | cím`, a hiányzó lista helyén `-`):

```text
#3 | Draft | nincs milestone | - | - | Egy Draft issue
#5 | Backlog | v0.2 | area/evals, needs-human | - | Elakadt issue | új komment a needs-human óta
#6 | Todo | v0.3 | needs-human | LOGIN | Válaszra váró issue | nincs komment a needs-human óta
#7 | nincs státusz | nincs milestone | - | - | Régi issue
```

Ha nincs nyitott issue: `nincs nyitott issue`. Ha a `needs-human` labelnek nincs `labeled` eseménye: `a needs-human felrakásának ideje nem olvasható ki`.

Nyers parancsok. A nyitott issue-k REST-en jönnek, minden oldal, mert a `gh issue list` JSON-mezői közt nincs státusz. A `--jq` szűrő oldalanként fut, és soronként egy issue-t ír ki, csak a használt mezőkkel, a törzs nélkül, mert a törzsekkel egy nagy repó kimenete túl nagy lenne. A `--slurp` a `--jq` mellett nem használható. A lista a PR-eket is tartalmazza, ezeket a `pull_request` mező alapján kihagyja.

```bash
gh api --paginate 'repos/OWNER/REPO/issues?state=open&per_page=100' --jq '.[] | {number, title, user: (.user | if . then {login, type} else null end), author_association, html_url, pull_request: (.pull_request != null), status: .status.name, milestone: .milestone.title, labels: [(.labels // [])[] | if type == "string" then . else .name end], assignees: [(.assignees // [])[].login]}'
```

Minden `needs-human` issue-nál: az issue eseményei (a `needs-human` label utolsó `labeled` eseményének `created_at` ideje), a kapcsolódó nyitott PR-ek (a `closedByPullRequestsReferences` alapból csak a nyitottakat adja; legfeljebb 20, ha 20 jön, `figyelmeztetés:`), majd a kommentek `created_at` ideje az issue-n, és minden kapcsolódó PR-en az issue-kommentek, a reviewk (`id`, `submitted_at`) és a review-kommentek (`pull_request_review_id`, `created_at`):

```bash
gh api --paginate --slurp 'repos/OWNER/REPO/issues/N/events?per_page=100'
gh api graphql -f query='query($owner: String!, $name: String!, $number: Int!) { repository(owner: $owner, name: $name) { issue(number: $number) { closedByPullRequestsReferences(first: 20) { nodes { number repository { nameWithOwner } } } lastEditedAt blockedBy(first: 50) { totalCount nodes { number state } } subIssues(first: 50) { totalCount nodes { number state status { category { key } } } } } } }' -f owner=OWNER -f name=REPO -F number=N
gh api --paginate --slurp 'repos/OWNER/REPO/issues/N/comments?per_page=100'
gh api --paginate --slurp 'repos/OWNER/REPO/issues/PR/comments?per_page=100'
gh api --paginate --slurp 'repos/OWNER/REPO/pulls/PR/reviews?per_page=100'
gh api --paginate --slurp 'repos/OWNER/REPO/pulls/PR/comments?per_page=100'
```

Egy komment akkor válasz, ha saját írta (a `user.type` értéke `User`, és az `author_association` értéke `OWNER` vagy `MEMBER`; az írási jog nem elég), és a `created_at` ideje későbbi, mint a label utolsó felrakása; egy review ugyanígy, a `submitted_at` idejével. A függőben lévő (PENDING) reviewnak nincs `submitted_at` ideje, ezért nem számít, és a kommentjei sem: egy review-komment csak akkor számít, ha a `pull_request_review_id` mezője üres, vagy egy beküldött (`submitted_at` idejű) review-ra mutat. Az idő a GitHub saját ideje, ezért más gépen vagy worktree-ben futó ágens is ugyanazt látja; egy helyi fájlba írt jelölő ezt nem tudná.

## Mi vár emberre: waiting

A nyitott `needs-human` issue-k, `#szám cím url` alakban. Ha nincs ilyen: `nincs emberre váró issue`.

```bash
node scripts/github-issue-flow.mjs waiting --repo OWNER/REPO
```

Nyers parancs: a REST issue-lista minden oldala, a PR-ek nélkül (a `pull_request` kulcs alapján). Nem a `gh issue list --label`, mert az egy label változása után egy ideig még a régi állapotot adhatja:

```bash
gh api --paginate --slurp 'repos/OWNER/REPO/issues?state=open&labels=needs-human&per_page=100'
```

## Meglévő issue-k a Projectbe: add-existing

Az Auto-add workflow csak az új vagy módosított issue-t teszi a Projectbe, a már meglévőt nem. Az `add-existing` a repó minden nyitott issue-ját (minden milestone, a Draftok is) beteszi a Project N-be, lezárt issue-t nem. Előbb kiolvassa a Project elemeit és a nyitott issue-kat, és csak utána ír. Ami már a Projectben van (az elem `content.url` értéke kis- és nagybetűtől függetlenül egyezik az issue `html_url` értékével), arra `ok:` sort ír, és nem hívja rá újra a `gh project item-add` parancsot. A Project saját draft eleme és más repó issue-ja nem számít.

```bash
node scripts/github-issue-flow.mjs add-existing --repo OWNER/REPO --project-owner OWNER --project N
```

Kimenet (próbafutás):

```text
ok: a #4 már a Projectben van
terv: gh project item-add 3 --owner OWNER --url https://github.com/OWNER/REPO/issues/5
terv: gh project item-add 3 --owner OWNER --url https://github.com/OWNER/REPO/issues/6
nyitott issue: 3, már a Projectben: 1, hozzáadás: 2
Próbafutás: a parancs nem futott le. Futtatás: --apply.
```

Az install ugyanezt végzi, ha `--add-existing` kapcsolót kap: a nézetek után, a kézi lépések előtt ([install.md](install.md#telepítés-a-szkripttel)).

Nyers parancsok, sorrendben: a Project elemei (legfeljebb 50 000, egy Project ennyit tartalmazhat, és ha ennyi jön, `figyelmeztetés:` sor), a nyitott issue-k REST-en, minden oldal (a PR-eket a `pull_request` kulcs alapján kihagyja), végül minden hiányzó issue-ra egy hozzáadás az issue `html_url` értékével (csak `--apply` mellett):

```bash
gh project item-list N --owner OWNER --format json --limit 50000 --jq '[.items[] | {type: .content.type, url: .content.url}]'
gh api --paginate 'repos/OWNER/REPO/issues?state=open&per_page=100' --jq '.[] | {number, title, user: (.user | if . then {login, type} else null end), author_association, html_url, pull_request: (.pull_request != null), status: .status.name, milestone: .milestone.title, labels: [(.labels // [])[] | if type == "string" then . else .name end], assignees: [(.assignees // [])[].login]}'
gh project item-add N --owner OWNER --url https://github.com/OWNER/REPO/issues/5
```

A `gh project item-list` a `--limit` értékéig maga lapoz (oldalanként 100 elem). A kimenete `{"items":[...],"totalCount":...}`, egy issue-elem `content` mezője `{"type":"Issue","number":...,"repository":"OWNER/REPO","url":...,"title":...,"body":...}`, a draft elemé `"type":"DraftIssue"`. A `--jq` szűrő ebből csak a `type` és az `url` értéket hagyja meg, elemenként egy objektumban. Az egyezést a cím adja, nem a `--repo` értéke, mert mindkét oldal a repó mostani nevével adja a címet: egy átnevezett repó régi nevével megadott `--repo` mellett a bent lévő issue így sem kerül be újra. A szkript a gh kimenetéből legfeljebb 64 MiB-ot olvas (a Node alapértéke 1 MiB): 50 000 elem így szűkítve legfeljebb nagyjából 10 MB.

## Indítás visszaolvasása: start

A draft PR megnyitása után futtatod. A draft PR csak akkor lépteti In progressre az issue-t, ha a PR az issue repójában vagy publikus repóban van, és a PR nyitója választhat státuszt; a `start` ezért visszaolvassa a státuszt. Ha már `started` kategóriájú (In progress, In review), `ok:` sort ír. Ha Backlog vagy Todo, a repó első `started` kategóriájú státuszára állítja (In progress), és visszaolvassa. Utána a szülő issue-t is In progressre állítja, ha nyitott és még nem az; ha a szülő Draft vagy nem állítható, `figyelmeztetés:` sort ír, de a gyerek állapotán nem változtat. Draft, lezárt vagy státusz nélküli issue-n semmit nem ír, és 1-gyel kilép.

```bash
node scripts/github-issue-flow.mjs start --repo OWNER/REPO N --branch BRANCH_NÉV --apply
```

`--apply` mellett a helyi pid fájlba írja a branch nevét, a kapcsolódó nyitott PR-eket, a státuszt és az indítás idejét. Nyers parancsok: a státusz kiolvasása (`gh api repos/OWNER/REPO/issues/N --jq .status`), a szülő (`gh api repos/OWNER/REPO/issues/N/parent --jq '{number, state}'`, 404, ha nincs), a választható státuszok (`gh api repos/OWNER/REPO/planning-statuses`) és az írás:

```bash
gh api -X PATCH repos/OWNER/REPO/issues/N -f 'status=In progress' --jq .status.name
```

## Függőségi hibák: problems

Csak olvas. A nyitott, nem Draft issue-k közül jelzi:

- `hiba:` egy elindult (`started` kategóriájú) issue-nak nyitott blokkolója van;
- `hiba:` egy szülő nem In progress, pedig egy gyereke már elindult;
- `hiba:` egy szülő nyitva van, pedig minden sub-issue-ja lezárult;
- `figyelmeztetés:` egy issue-nak 50-nél több blokkolója vagy sub-issue-ja van, ezt kézzel nézed meg.

A Draft issue-król csak a darabszámot írja ki, a tartalmukat nem olvassa. 0-val lép ki, ha nincs `hiba:` sor. Indítás, státuszváltás, merge és lezárás után érdemes újra futtatni.

```bash
node scripts/github-issue-flow.mjs problems --repo OWNER/REPO
```

Nyers parancs: a nyitott issue-k a blokkolóikkal és sub-issue-ikkal, minden oldalról (ugyanezt olvassa a `queue` is):

```bash
gh api graphql --paginate --slurp -f owner=OWNER -f name=REPO -f query='query($owner: String!, $name: String!, $endCursor: String) { repository(owner: $owner, name: $name) { issues(states: OPEN, first: 100, after: $endCursor) { pageInfo { hasNextPage endCursor } nodes { number author { login __typename } authorAssociation labels(first: 100) { nodes { name } } status { name category { key } } parent { number } blockedBy(first: 50) { totalCount nodes { number state } } subIssues(first: 50) { totalCount nodes { number state status { category { key } } } } } } } }'
```

## Végrehajtási gráf: graph-json, graph-html

Egy HTML oldal, amelyen fentről lefelé halad a munka: soronként egy kör, oszloponként egy milestone, és nyíl megy minden blokkolóból az issue-ba, amely rá vár. Az egy körben álló issue-k egyszerre futhatnak. Egy dobozra állva a teljes út kiemelődik, visszafelé (mire vár) és előre (mi vár rá) is, kattintásra megnyílik az issue.

- **Mikor:** több issue vagy egy milestone tervezésekor mindig, a létrehozás előtt és után is. Egy függőségi él minden változása után is, hogy a körkörös függőség kiderüljön ([Dependencies](#dependencies-what-an-issue-waits-for-and-what-waits-for-it), 4. lépés). Máskor akkor, ha a user HTML-ben kéri a gráfot; ha nem mondja, mermaid ábrát kap ([work.md](work.md#indítás-és-párhuzamosság)).
- **Adat:** a meglévő issue-k adatait a `graph-json` tölti le, az ágens nem emlékezetből írja. Csak a létrehozás előtti gráf JSON-ját írja az ágens, a leírt tervből.
- **Külsős issue-ja:** a cím és a felirat helyett `(külsős írta, a címét a read mutatja)` áll, mint a listákban ([outsiders.md](outsiders.md)); az issue a dobozra kattintva olvasható.
- **The page goes to the user exactly as `graph-html` wrote it:** its colors, texts and layout are not edited, and nothing is added to it, unless the user asked for exactly that change.
- **Hely:** a JSON és a HTML az operációs rendszer ideiglenes mappájában marad, a repóba nem kerül.

```mermaid
flowchart TD
    A{"Az issue-k már a GitHubon vannak?"} -->|nem| B["Az ágens a tervből megírja a JSON-t egy ideiglenes mappába"]
    A -->|igen| C["graph-json, tervezéskor és egy függőségi él változása után --draft kapcsolóval"]
    C --> D["Az ágens megírja a pótolandó rövid feliratokat"]
    B --> E["graph-html"]
    D --> E
    E --> F{"Hibát ír ki?"}
    F -->|igen, a letöltött adatban körkörös függőség| L{"Van a körön él, amelyet az ágens az imént maga állított be?"}
    L -->|igen| M["Az ágens ezt az élt visszaveszi, és a többi issue-hoz illő sorrendet állít be a GitHubon"]
    M --> C
    L -->|nem| N["A user dönt, melyik függőség törlődik a GitHubon"]
    N --> C
    F -->|igen, más hiba| G["A megnevezett hibák javítása a JSON-ban"]
    G --> E
    F -->|nem| H["The user opens the HTML, exactly as graph-html wrote it"]
    H --> I{"Terv, amelyet a user jóváhagyott?"}
    I -->|igen| J["Draft issue-k létrehozása a blokkolóikkal"]
    J --> C
    I -->|nem, a terven változtat| B
    I -->|nem terv, kész gráf| K(["Kész"])
    I -->|"no plan, but the user asks for another label"| O["The agent changes the label in the JSON"]
    O --> E
```

1. **A létrehozás előtt.** Az ágens a `mktemp -d` mappájába írja a `graph.json` fájlt, és lefuttatja a `graph-html` parancsot, amely a HTML-t egy másik ideiglenes mappába írja, és kiírja az útvonalát. A még nem létező issue `id`-je egy rövid szöveg, `url`-je nincs, ezért a doboza nem kattintható.
2. **A létrehozás után.** A `graph-json --draft` letölti az issue-kat (az új issue-k még Draftok), és kiírja a JSON útvonalát. Ahol a cím nem fér el a dobozban, a `label` üres, és egy `pótolandó:` sor jelzi: a feliratot a terv JSON-jából veszed át, vagy megírod. Utána `graph-html`.
3. **Kész repóról.** Ugyanez `--draft` nélkül: a Draft issue-k kimaradnak. Ha egy issue-t egy kimaradt Draft vagy egy másik repó issue-ja blokkol, `figyelmeztetés:` sor jelzi, mert ez a nyíl nem látszik: ezt a sort szó szerint, az üzenetben mutatod meg a usernek, nem a HTML-be írva, mert az issue a gráfon korábbi körben áll, mint ahogy indulhat.

```bash
node scripts/github-issue-flow.mjs graph-json --repo OWNER/REPO --draft
node scripts/github-issue-flow.mjs graph-html --json /a/kiírt/útvonal/graph.json
```

A JSON alakja, egy meglévő és egy tervezett issue-val:

```json
{
  "repo": "REPO",
  "title": "Végrehajtási gráf",
  "date": "2026-12-23",
  "milestones": ["Bejelentkezés"],
  "issues": [
    { "id": 12, "title": "A bejelentkező űrlap elkészítése", "label": "Bejelentkező űrlap", "url": "https://github.com/OWNER/REPO/issues/12", "milestone": "Bejelentkezés", "blockedBy": [] },
    { "id": "jelszocsere", "title": "Elfelejtett jelszó cseréje e-mailben", "label": "Jelszócsere", "milestone": "Bejelentkezés", "blockedBy": [12] }
  ]
}
```

- `label`: a doboz felirata, legfeljebb 3 sor, soronként 19 karakter. A teljes `title` a doboz fölé állva olvasható. A label that `graph-json` filled in stays as it is, unless the user asked for another one or approved another one in the plan; you write only the missing ones, and those of a plan. The user has to understand such a label without the title: name the problem or the result in plain words. The name of a workflow, or a term that only the issue explains, says nothing in a box.
- `repo`: a böngészőfül címébe kerül, elhagyható.
- `milestones`: a nyitott milestone-ok neve az oszlopok sorrendjében, a szín is ebből jön. A `graph-json` a lezárt issue-kkal együtt számolja, így egy elkészült issue nem változtatja meg az oszlopok sorrendjét és színét. Amelyik milestone-ban nincs megjeleníthető issue, annak nincs oszlopa. Tervnél elhagyható, akkor a szkript a tervezett issue-kból számolja.
- `blockedBy`: csak a blokkolók `id`-je. A köröket, a színeket és a más úton is következő (csak kiemeléskor látszó) nyilakat a szkript számolja.
- `milestone`: `null`, ha nincs. Az ilyen issue-k az utolsó, „Nincs milestone” oszlopba kerülnek.

Hibás JSON-nál a `graph-html` minden mező hibáját egyszerre kiírja, HTML-t nem ír, és 1-gyel lép ki. A körkörös függőséget is jelzi (például `#2 vár rá: #4 vár rá: #2`), de ha több körnek közös issue-ja van, vagy egy `id` vagy `blockedBy` hibás (például egy `id` kétszer szerepel), nem biztos, hogy mindegyiket kiírja: ezért a javítás után újra lefuttatod. A `graph-json` által letöltött körkörös függőség a GitHubon is megvan, és egyik érintett issue sem indulhat el: ezt nem a JSON-ban javítod, mert a gráf akkor eltérne a GitHubtól. Az ágens csak azt az élt veszi vissza a GitHubon, amelyet az imént maga állított be, és amely a körön van; a kör minden más éléről a user dönt. Utána újra `graph-json` és `graph-html`.

**Példa.** A user egy „Bejelentkezés” milestone-t kér 12 issue-val. Az ágens megírja a tervet és a JSON-t, a user a HTML-en látja, hogy az 1. körben három issue futhat egyszerre, és jóváhagyja. Létrejön a 12 Draft issue a blokkolóival, a `graph-json --draft` letölti őket, és a user a második HTML-ről már az issue-kra kattint.

## Issue-nkénti beállítás: settings

Ha a user egy issue-ra más szabályt kér, az ágens azt követi, és a `settings` paranccsal az issue egy megjelölt kommentjébe írja, hogy egy másik session vagy gép is lássa. Magától akkor írja, ha az issue-nak nincs függősége (`dependencies`). A komment első sora `<!-- github-issue-flow:settings -->`; ezt csak a szkript írja. Ismert kulcsok:

| Kulcs | Értékek | Jelentése |
|---|---|---|
| `merge` | `agent`, `user` | ki mergel a review után (alapból az ágens) |
| `stuck` | `advisor`, `issue` | elakadáskor előbb az advisor dönt, vagy minden kérdés rögtön az issue-ba megy (alapból `advisor`) |
| `dependencies` | egysoros szöveg | az issue-nak nincs függősége, és miért nincs ([Függőség](#dependencies-what-an-issue-waits-for-and-what-waits-for-it)) |

Más kisbetűs kulcs (`a-z`, `0-9`, `-`) bármilyen egysoros értéket kaphat, például egy lépésre vonatkozó külön szabályt. Kapcsoló nélkül csak olvas, és frissíti a helyi pid fájlt; `--set` és `--unset` mellett a kommentet írja (ha még nincs, létrehozza), `--apply` mellett utána a pid fájlt is:

Beállításkommentnek csak az a megjelölt komment számít, amelynek a szerzője saját ([outsiders.md](outsiders.md)), mert a jelölést bárki beírhatja, aki kommentelhet. Más megjelölt kommentet a szkript sima kommentnek vesz, és nem olvas belőle szabályt. Egy ismert kulcs ismeretlen értékét (például `merge: everyone`) `figyelmeztetés:` sorral kihagyja.

```bash
node scripts/github-issue-flow.mjs settings --repo OWNER/REPO N
node scripts/github-issue-flow.mjs settings --repo OWNER/REPO N --set merge=user --set stuck=issue --apply
node scripts/github-issue-flow.mjs settings --repo OWNER/REPO N --unset stuck --apply
```

A beállításkomment nem számít válasznak a `needs-human` után (a `list` kihagyja). Nyers parancsok: a kommentek (`gh api --paginate --slurp 'repos/OWNER/REPO/issues/N/comments?per_page=100'`), új komment (`gh api -X POST repos/OWNER/REPO/issues/N/comments -f body=...`), meglévő frissítése (`gh api -X PATCH repos/OWNER/REPO/issues/comments/KOMMENT_ID -f body=...`).

## Helyi pid fájlok: pid, pid-delete

A pid fájl issue-nként egy JSON fájl a gépen: a repó, az issue száma, a branch, a kapcsolódó PR-ek, a státusz, a beállítások és a frissítés ideje. Gyorsítótár: a mérvadó adat a GitHubon van, és a pid fájlt csak a szkript írja (`start`, `settings`), olvassa, keresi és törli. Az ágens a fájlokat közvetlenül nem nyitja meg és nem szerkeszti.

A helye a projekt `.github-issue-flow/` mappája: a projekt az a git repó, amelynek a mappájából (vagy almappájából) a szkript fut, azon belül `<owner>/<repo>/<szám>.json` (kisbetűvel). Az első pid fájl írásakor a szkript a projekt `.gitignore`-jába felveszi a `.github-issue-flow/` sort (ha a fájl nincs meg, létrehozza), kivéve ha a git a mappát már figyelmen kívül hagyja; ezt egy `ok: a .gitignore-ba felvéve` sor jelzi. Így a pid fájlok soha nem kerülnek commitba. Git repón kívül és a skill saját mappájából futtatva a pid parancsok semmit nem írnak, és 2-vel kilépnek.

```bash
node scripts/github-issue-flow.mjs pid
node scripts/github-issue-flow.mjs pid --repo OWNER/REPO --issue N
node scripts/github-issue-flow.mjs pid --find merge=user
node scripts/github-issue-flow.mjs pid-delete --repo OWNER/REPO --closed --apply
node scripts/github-issue-flow.mjs pid-delete --repo OWNER/REPO --issue N --apply
```

A `pid` soronként ír: `#szám | repó | branch | PR-ek | státusz | beállítások | frissítve`. A `--find KULCS=ÉRTÉK` a beállítások és a mezők (`branch`, `status`) között keres. A `pid-delete --closed` egyenként kiolvassa a pid fájlok issue-it a GitHubról, és a lezártakét törli; `--apply` nélkül csak kiírja, mit törölne.

## Egy issue státusza

A státusz neve (`Draft`, `Backlog` és a többi):

```bash
gh api repos/OWNER/REPO/issues/N --jq .status.name
```

A teljes státusz egy objektum (`id`, `name`, `category`) vagy `null`: `gh api repos/OWNER/REPO/issues/N --jq .status`. A repóban választható státuszok, megjelenítési sorrendben: `gh api repos/OWNER/REPO/planning-statuses`.

## Lezárás Not planned vagy Duplicate okkal

Az issue bármelyik lépésből lezárható más okkal; ember zárja le, vagy az ágens a user kérésére. A REST módosítás `status` mezője ezt is fogadja; a válasz a státusz neve.

Not planned, ha a munka mégsem kell:

```bash
gh api -X PATCH repos/OWNER/REPO/issues/N -f 'status=Not planned' --jq .status.name
```

Duplicate, ha egy másik issue ugyanazt kéri. A `duplicate_issue_id` kötelező, egész szám: az eredeti issue azonosítója (`id`), nem a száma. Előbb kiolvasod, aztán a `-F` egész számként küldi. A válasz `--jq .status.name` értéke mutatja, sikerült-e (`Duplicate`):

```bash
gh api repos/OWNER/REPO/issues/EREDETI_SZÁM --jq .id
gh api -X PATCH repos/OWNER/REPO/issues/N -f status=Duplicate -F duplicate_issue_id=ID --jq .status.name
```

Mindkét státusz lezárt státusz: a nyitott issue-t a státusz kiválasztása lezárja (Not planned: „Closed as not planned”, Duplicate: „Closed as a duplicate”). Ha a `state` vagy a `state_reason` mező is megy a hívásban, a `status` mezővel összhangban kell lennie.

## Új milestone

A milestone egy kiadás vagy egy nagyobb cél. A neve bármi lehet (például `v0.2` vagy `Bejelentkezés`), a leírásába egy mondat kerül arról, mit tud majd a kiadás. Leírás nélkül nem hozod létre; a verify az üres leírást hibának jelzi.

```bash
gh api -X POST repos/OWNER/REPO/milestones -f title=v0.2 -f description='Az eval üres prompt fájlon is lefut.'
```

Lezárás, ha a milestone összes issue-ja lezárult (a `MILESTONE_SZÁM` a lista első oszlopa):

```bash
gh issue list --repo OWNER/REPO --milestone v0.2 --state open
gh api --paginate 'repos/OWNER/REPO/milestones?state=open&per_page=100' --jq '.[] | [.number, .title, .open_issues]'
gh api -X PATCH repos/OWNER/REPO/milestones/MILESTONE_SZÁM -f state=closed
```

