# Szabályok

## Tartalom

- [Minden adatnak egy helye van](#minden-adatnak-egy-helye-van)
- [Draft: mikor és mire](#draft-mikor-és-mire)
- [Mikor vehet fel issue-t az ágens](#mikor-vehet-fel-issue-t-az-ágens)
- [Ki mit állít](#ki-mit-állít)
- [Típus](#típus)
- [Labelek: ki teszi fel, ki veszi le](#labelek-ki-teszi-fel-ki-veszi-le)
- [Ha az ágens elakad](#ha-az-ágens-elakad)
- [Lezárás más okkal: Not planned, Duplicate](#lezárás-más-okkal-not-planned-duplicate)
- [Milestone](#milestone)
- [Párhuzamosan vagy egyesével](#párhuzamosan-vagy-egyesével)
- [Ami nem label, és hová kerül helyette](#ami-nem-label-és-hová-kerül-helyette)
- [Project és nézetek](#project-és-nézetek)
- [Később, ha kell: választható bővítések](#később-ha-kell-választható-bővítések)

## Minden adatnak egy helye van

Az issue hordoz mindent. A típus megmondja, milyen munka, a státusz, hogy hol tart és felveheti-e már ágens, a label, hogy elakadt-e és melyik részt érinti, a milestone, hogy melyik kiadásba kerül. A Project csak megmutatja ezeket együtt. Minden kérdésre pontosan egy hely felel; ugyanaz az adat nem kerül két helyre. Az issue-nkénti beállítás (például ki mergel) az issue megjelölt beállításkommentjében él. A helyi pid fájl ennek és a futó munka adatainak (branch, PR, státusz) gyorsítótára, nem igazságforrás: csak a szkript írja, olvassa, keresi és törli, és ha eltér a GitHubtól, a GitHub számít.

## Draft: mikor és mire

A Draft az issue natív státusza, nem label.

| Kérdés | Válasz |
|---|---|
| Mit jelent? | Az issue még nincs kész. Ágens magától nem kezd bele; a user kérésére megírja, elolvassa és módosítja. |
| Mikor állítod Draftra? | Új issue-nál, amíg nincs benne a cél, az, hogy miből látszik, hogy kész, és hogy hogyan kell ellenőrizni. Akkor is, ha kérdés merül fel, amire még nincs válasz. |
| Mikor veszed le? | Amikor mindhárom benne van, és a függősége meg van vizsgálva. The section `## Kutatás` also has to say what was searched on the web, and what was found or that nothing was. Ilyenkor Backlogra állítod (`ready`), és onnantól ágens felveheti. |
| Ki állítja? | Ember, vagy ágens a user kérésére. Az ágens által létrehozott új issue Draftként indul. |

- A felületen létrehozott új issue alapból Backlog státuszt kap, ezért létrehozáskor a Draftot választod ki.
- A Draft nincs benne a GitHub súgóoldalának státusztáblázatában, a REST API viszont visszaadja. Az issue-státusz public preview, ezért a GitHub változtathat rajta.
- Az ágens új issue-jának pontos hívása: [manage.md](manage.md#új-issue-draftként).

## Mikor vehet fel issue-t az ágens

1. Ágens magától csak olyan issue-n kezd dolgozni, amely Backlog vagy Todo státuszú, és nincs hozzá ember rendelve.
2. A munkát a user kérése indítja. Az ágens ebből a körből veszi fel az issue-kat: a `queue` listázza (Backlog vagy Todo, senkihez nem rendelve, `needs-human` label nélkül, minden milestone-ból, nyitott blokkoló és nyitott sub-issue nélkül, külsős issue-ját csak `accepted` labellel). Az Agent-ready nézet (`status:Backlog,Todo no:assignee`) a Projectbe került Backlog és Todo issue-kat mutatja, a `needs-human` labelűekkel együtt.
3. Az ágens ugyanazzal a GitHub-fiókkal dolgozik, mint a user, ezért az issue-hoz senkit nem rendel. Az issue-t a kapcsolódó draft PR lépteti In progress státuszra, és a `start` ezt visszaolvassa: ha nem váltott, az ágens állítja át, és a szülő issue-t is. Felvétel előtt a `free` paranccsal csak olvasva újra megnézi, szabad-e még: nyitott, Backlog vagy Todo, senkihez nincs rendelve, nincs rajta `needs-human` label, nincs kapcsolódó nyitott PR-je, nincs nyitott blokkolója és nyitott sub-issue-ja, és ha külsős írta, elfogadták, és azóta nem változott. Ha nem szabad (például egy másik session már felvette, vagy a kérdései még válaszra várnak), kihagyja.
4. Ha egy munkát embernek kell elvégeznie, az ember magát rendeli hozzá (`gh issue edit N --repo OWNER/REPO --add-assignee @me`); a GitHub ekkor Todo státuszra lépteti. Olyan issue-t, amelyhez ember van rendelve, ágens nem vesz fel.
5. A státusz nélküli issue-t ágens nem veszi fel; a `queue` kiírja a darabszámukat, hogy ember státuszt adjon nekik, vagy a user kérésére az ágens.
6. Ha az issue még nem elég világos, Draft marad. Ezt a szabályt a célrepó ágenseknek szóló utasításfájljába is érdemes beleírni.

## Ki mit állít

| Mit | Ki | Hogyan |
|---|---|---|
| Az issue megírása és módosítása Draftként | ember, vagy ágens a user kérésére; az ágens által létrehozott új issue Draftként indul | [manage.md](manage.md#új-issue-draftként) |
| Draftból Backlogra | ember, vagy ágens a user kérésére | `ready` |
| Todo, In progress, In review, Done | a GitHub magától, az ember hozzárendelése és a kapcsolódó PR alapján | [manage.md](manage.md#a-szkript-napi-parancsai) |
| In progress, ha a draft PR nem léptette, és a szülő issue In progressre | az ágens, a draft PR után | `start` |
| `needs-human` fel | az ágens magától, amikor elakad, a kérdések megírása után | `needs-human` |
| `needs-human` le | ember, vagy ágens a user kérésére, a válasz után | `answered` |
| `area/<név>` | aki az új issue-kat rendezi | `gh issue edit N --add-label area/<név>` |
| Függőség, vagy hogy nincs | aki az issue-t létrehozza, rendezi vagy módosítja | [manage.md](manage.md#dependencies-what-an-issue-waits-for-and-what-waits-for-it) |
| Független review | a fresh run, not the one that wrote the code; it repairs only where the skill `pull-requests` lets the reviewer repair, and that skill also says when no independent review is needed | `gh pr review` |
| Merge | az ágens a szükséges review-k után; ha a user mást kér (`merge=user`), a user | `gh pr merge` |
| Issue-nkénti beállítás | az ágens, amikor a user egy issue-ra más szabályt kér, vagy az issue-nak nincs függősége | `settings` |
| Lezárás Not planned vagy Duplicate okkal | ember, vagy ágens a user kérésére | [manage.md](manage.md#lezárás-not-planned-vagy-duplicate-okkal) |

Ember csak az első lépéseket (Draftként megírás, Backlogra állítás, a munka kérése) csinálja, vagy a kérésére az ágens; utána az ágens dolgozik a mergeig, a státuszt a GitHub lépteti, és a `start` visszaolvassa. A merge-et az ágens végzi a szükséges review-k után, hacsak a user mást nem kér. A szkript nem tudja, ki futtatja: minden lépést, amelyet ember tesz, az ágens is megtehet a user kérésére. Magától az ágens csak a `queue` köréből vesz fel munkát.

## Típus

- Az alap három elég: Bug (valami hibás), Feature (új képesség), Task (minden más munka).
- A típus helyettesíti a `bug` és az `enhancement` labelt.
- Nagy munkát sub-issue-kra bontasz, ehhez nem kell külön típus.

## Labelek: ki teszi fel, ki veszi le

A label négy dologra kell: jelezni, hogy az ágens elakadt, elfogadni egy külsős issue-ját, megmondani, hogy a repó melyik részét érinti az issue, és megjelölni, hogy egy elküldött szövegben útvonal áll.

| Label | Jelentése | Ki teszi fel |
|---|---|---|
| `needs-human` | az ágens elakadt, emberi döntés kell | az ágens magától, amikor elakad, a kérdések megírása után; ember veszi le a válasz után, vagy ágens a user kérésére |
| `accepted` | külsős nyitotta, és a user elfogadta: ágens felveheti ([outsiders.md](outsiders.md#szabályok)) | a user, vagy ágens a user kérésére |
| `area/<név>` | a repó érintett része, például `area/prompts`, `area/evals` | aki az új issue-kat rendezi |
| `path-leak` | a text of the issue or the pull request contains the path of a home folder | a workflow that checks the texts, with a comment that links to the text; after whoever wrote the text has removed the path and the earlier versions that contain it, a member of the organization takes it off |

Más labelt az ágens csak kérésre tesz fel. Hogy az ágens felveheti-e az issue-t, azt a státusz mondja meg, nem label, mert egy „kész” vagy „még nem kész” label egy második igazságforrás lenne, amely eltérhet a státusztól. Area labelből legalább 2 van, felső határ nincs: egy nagy repónak annyi lehet, ahány része van. A nevük a repó saját részei.

## A path that was sent: `path-leak`

The label says that a text of this issue or pull request contains the path of the home folder of a person. The comment next to it links to the text and does not repeat the path.

1. **A comment:** delete it and send it again without the path. Deleting it removes its earlier versions too. The user's request to work on the issue covers this for a comment that the agent wrote itself; for every other one, ask the user.
2. **A description or a review:** edit it, so that the path is gone. This holds for a text that the agent wrote itself; for every other one, ask the user. The earlier version stays readable until somebody deletes it in the browser: "edited" at the top of the text, the version, "Options", "Delete revision from history" ([GitHub Docs](https://docs.github.com/en/communities/moderating-comments-and-conversations/tracking-changes-in-a-comment)). `gh` and the public API cannot do this ([request for it](https://github.com/cli/cli/issues/14387)), so ask the user to do it.
3. **A title:** change it, with the limit of step 2. The timeline of the issue still shows the old title, so tell the user.
4. Take the label off when no version contains the path any more: `gh issue edit N --repo OWNER/REPO --remove-label path-leak`.

The label is created once per repository:

```bash
gh label create path-leak --repo OWNER/REPO --color d1242f --description 'A text contains the path of a home folder'
```

## Ha az ágens elakad

First the agent searches the web again, with other words than before, and runs a trial where it can decide. Utána a tanácsadó ágens (advisor) dönt mindenben, ami a meglévő szabályokból, döntésekből és az issue szövegéből eldönthető. Ami így sem dönthető el, vagy ha nincs advisor, az rögtön az issue-ba kerül, ezekkel a lépésekkel. Ha a user munka közben más módot kér, azt követed, és a `settings` paranccsal az issue-ba írod (`stuck=issue`: minden kérdés rögtön hozzá megy). A részletek: [work.md](work.md#ha-az-ágens-elakad).

1. A kérdéseit számozva a PR-be írja, vagy ha még nincs PR, az issue-ba.
2. Csak utána teszi fel magától a `needs-human` labelt (`needs-human` parancs). Az issue megjelenik a Rád vár nézetben.
3. Az ember ugyanott válaszol. Az ágens és a user ugyanazzal a fiókkal ír, ezért a komment szerzője nem mutatja, ki írta: a label után írt minden komment válasz, amelyet nem bot és nem külsős írt. A `list` a `needs-human` issue-knál kiírja, jött-e ilyen komment vagy beküldött review a label utolsó felrakása óta (az issue-n és a kapcsolódó nyitott PR-en).
4. Amíg a `needs-human` rajta van, az ágens nem ír sem az issue-ba, sem a kapcsolódó PR-be, mert a saját kommentje is válasznak számítana. Ha újabb kérdése van, előbb `answered`, aztán megírja a kérdést, végül újra `needs-human`: a már fent lévő label újbóli felrakása nem ad új `labeled` eseményt.
5. A labelt az ember leveszi, vagy a user kérésére az ágens (`answered` parancs). Az ágens csak ezután folytatja.

## Lezárás más okkal: Not planned, Duplicate

- Az issue bármelyik lépésből lezárható más okkal: Not planned, ha a munka mégsem kell, Duplicate, ha egy másik issue ugyanazt kéri. Ember zárja le, vagy ágens a user kérésére.
- A lezárás a `status` mezővel megy; a Duplicate-hez a `duplicate_issue_id` is kell, az eredeti issue azonosítója. A pontos hívás: [manage.md](manage.md#lezárás-not-planned-vagy-duplicate-okkal).
- A `duplicate` és a `wontfix` label helyett ez a két státusz áll.

## Milestone

- A milestone egy kiadás vagy egy nagyobb cél: azt mondja meg, mi kerül bele. Arra nem való, hogy beosszuk vele, ki melyik héten mit csinál.
- A neve bármi lehet: verzió (`v0.2`), vagy a cél neve (`Bejelentkezés`). A leírásába egy mondat kerül arról, mit tud majd a kiadás.
- Az install első milestone-ja alapból `v0.1`; más nevet a `--milestone` ad.
- Több milestone is futhat egyszerre: az ágens bármelyik nyitott milestone felvehető issue-ját felveheti.
- Sprintre és hétre nem kell milestone. Ha egyszer szükség lesz rá, a Project Iteration mezője való erre (lásd: [Később, ha kell](#később-ha-kell-választható-bővítések)).

A `queue` minden milestone felvehető issue-it listázza; a `queue --milestone` egy nyitott milestone-ra szűkít. Új milestone leírás nélkül nem jön létre (az install `--milestone-description` nélkül 2-vel kilép), és a verify hibának jelzi az üres leírású milestone-t.

## Párhuzamosan vagy egyesével

- Amikor a user munkát kér, az ágens alapból egyszerre veszi fel az összes felvehető issue-t (a `queue` listáját).
- Ha egyesével kéred, sorban halad, és a következőt csak az előző lezárása után kezdi el. A sor szám szerint növekvő (a `queue` kimenetének sorrendje).

## Ami nem label, és hová kerül helyette

| Régi label | Helyette |
|---|---|
| `agent-ready`, `needs-info` | státusz: Backlog, illetve Draft |
| `bug`, `enhancement` | issue típus: Bug, Feature (minden más munka: Task) |
| `priority:*` (például `priority:high`) | Priority issue mező (beépített) |
| `size:*` (például `size:L`) | Effort issue mező (beépített) |
| `duplicate`, `wontfix` | státusz: Duplicate, Not planned |
| `in progress` | státusz: In progress |

Az install a `bug`, `enhancement`, `duplicate`, `invalid`, `wontfix` és `question` labelt a telepítés részeként törli. Törlés előtt labelenként kiírja, melyik issue-n van rajta (nyitott és lezárt), próbafutásban is, mert a törléssel minden issue-ról lekerül, a lezártakról is. Törölni csak `--apply` mellett töröl.

A `good first issue` és a `help wanted` maradhat, ha a repó nyílt forrású és külső közreműködőket vár.

## Project és nézetek

- Egy Project van, öt nézettel. Az install az általa létrehozott új Projectből törli a GitHub által adott alapnézetet; meglévő Projectből nézetet nem töröl, a verify az ötön kívüli minden nézetet hibának jelez. A Projectben semmi új adat nincs: az issue-k státuszát, labeljeit és mezőit mutatja, más-más szűrővel. Új Project-mezőt nem kell létrehozni.
- A Project Status opcióinak neve egyezik az issue-státuszokkal: Draft, Backlog, Todo, In progress, In review, Done. Csak egyező név esetén szinkronizál (kis- és nagybetűtől, szóköztől és emojitól függetlenül).
- A státusz-szinkront a Project Workflows beállításai közt be kell kapcsolni, mert alapból ki van kapcsolva; ehhez nincs API.
- Work whose review has accepted it, and which waits for the CI or the merge, stands in the column In review of the Board. Work under review is a draft pull request and stands in In progress. Neither needs a view of its own.
- A Priority és az Effort beépített issue-mező, a Projectben oszlopként megjeleníthető.

| Nézet | Elrendezés | Szűrő | Mire való |
|---|---|---|---|
| Board | Board, oszlopok a Status szerint | nincs | napi kép: mi hol tart |
| Agent-ready | Table | `status:Backlog,Todo no:assignee` | amit ágens felvehet (a Projectbe került issue-k közül) |
| Rád vár | Table | `label:needs-human` | ahol az ágens elakadt |
| Táblázat | Table, milestone-onként csoportosítva | nincs | minden issue egy listában, kiadásonként |
| Milestone-kanban | Board, oszlopok a Status szerint, sávok milestone-onként | nincs | kártyás tábla milestone-onként külön sávban |

## Később, ha kell: választható bővítések

Ezek nincsenek a beállításban, a szkript nem telepíti őket. Bármikor hozzáadhatók; az első oszlop mondja meg, mikor van rájuk szükség.

| Mikor | Mit adj hozzá |
|---|---|
| Rendszeres ciklusokban tervezel | Iteration mező a Projectben (1-2 hét), és egy `iteration:@current` nézet. |
| Az ágens olyan munkába is belekezd, amit embernek kellene csinálnia | Executor mező: Agent / Agent + human check / Human-only. |
| Biztonsági vagy publikus API-t érintő változások | `risk:security`, `risk:public-api` label, és ezekhez kötelező review: ember, vagy ágens a user kérésére. |
| Külsősök küldenek AI-val írt PR-t | A PR-sablonban egy kérdés, készült-e AI-val, és ebből `provenance:*` label. |
| GitHub Actions indítja az ágenst | Gépi labelek: `ai:working`, `ai:done`, `ai:failed`. Az `ai:done` csak akkor kerüljön fel, ha van nyitott PR. |
| Több repó tartozik a munkához | Ugyanaz a Project, több linkelt repóval. |
