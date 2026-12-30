# A munka menete: indítástól a lezárásig

## Tartalom

- [Az issue előkészítése](#az-issue-előkészítése)
- [Indítás és párhuzamosság](#indítás-és-párhuzamosság)
- [Végrehajtás](#végrehajtás)
- [Ha az ágens elakad](#ha-az-ágens-elakad)
- [PR, review és merge](#pr-review-és-merge)
- [Lezárás](#lezárás)
- [Ha a user mást kér](#ha-a-user-mást-kér)

Ez a fájl azt írja le, hogyan halad egy issue munkája. A parancsok részletei: [manage.md](manage.md), a szabályok (Draft, státusz, labelek): [rules.md](rules.md). Hogy melyik ágens vagy modell kódol, azt a skill nem szabja meg: ezt a munkaterület más szabályai és a user utasításai döntik el.

## Az issue előkészítése

1. Minden feladathoz előbb issue készül, valódi, feladatra szabott és objektíven ellenőrizhető elfogadási kritériumokkal. A munka csak ezután indul: az issue addig Draft, amíg a cél, a kész állapot és az ellenőrzés módja nincs benne ([rules.md](rules.md#draft-mikor-és-mire)).
2. Egy levél-issue egy munkaegység: egy ág, egy PR, önmagában ellenőrizhető. A nagyobb munka ilyen issue-kra bomlik, és a szülő és a gyerek kapcsolata a GitHubon is be van állítva ([manage.md](manage.md#sub-issue-k)).
   **Exception: small issues that belong together share one branch and one pull request,** because every pull request has its own review, its own CI run and its own merge. An issue of larger development never joins such a group.
   - Issues belong together when they touch the same part of the code, and none of them waits for another open issue. Between two members there is no blocked-by edge, because one pull request delivers both ([manage.md](manage.md#dependencies-what-an-issue-waits-for-and-what-waits-for-it), step 3).
   - Each issue has its own commit, with its key and with its own test that fails without the repair.
   - The description of the pull request has a line of its own for each issue, `Closes #N`: GitHub closes only the issues that have the keyword in front, and links [at most ten](https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/linking-a-pull-request-to-an-issue). A commit message, also that of the squash, says `Refs: #N` and never `Closes`, because it would close an issue that left the group.
   - The title of the pull request carries the keys of all its issues, `(#12, #13)`; when they do not fit, it carries none, and the `Closes` lines name them.
   - `free` runs for each issue before the pull request is opened, because it refuses an issue that already has a linked one; `start` runs for each issue after it. Each keeps its own acceptance criteria and evidence.
   - An issue that gets stuck leaves the group, so that it does not hold up the others: take its commit out with `git revert`, delete its `Closes` line and its key in the title, examine its dependencies again, and give it a pull request of its own.
   **The other exception is a big piece of work,** as the section with this name in the skill `pull-requests` says: its issue names the parts, each part has a small pull request into the collecting branch, and only the last pull request, into the default branch, has the line `Closes #N`, because GitHub [ignores it](https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/linking-a-pull-request-to-an-issue) in a pull request into another branch. `start` runs after the pull request of the first part is open, and sets the status itself.
3. A függőség él a GitHub-issue-k között (blocked by), nem csak a szövegben. A gráf körmentes. Two issues that run at the same time do not write the same function and do not make the same decision, with two exceptions; they may write the same file, and then only their merges come one after the other. The steps of the examination and the exceptions: [manage.md](manage.md#dependencies-what-an-issue-waits-for-and-what-waits-for-it).
4. **Kevés issue.** Ami összetartozik, egy issue-ba kerül. Új issue csak akkor nyílik, ha a változás nem mehet ugyanabba a PR-be; előtte átnézed a nyitott issue-kat (`list`), és leírod, miért nem. For a defect found during the work this reason is mandatory in the issue and in the pull request, in the form that step 1 of [SKILL.md](../SKILL.md) gives.
5. Ha a repónak van issue-sablonja, az issue szakaszai azt követik.

## Indítás és párhuzamosság

1. Egy issue csak akkor indul, ha minden blokkolója lezárult, és nincs nyitott sub-issue-ja. A `queue` és a `free` ezeket kihagyja, és kiírja, miért.
2. **A cél a párhuzamos munka.** Amikor a user munkát kér, minden felvehető issue egyszerre indul, hacsak a user nem kéri egyesével ([rules.md](rules.md#párhuzamosan-vagy-egyesével)).
3. Indításkor: `free`, branch, draft PR (`Closes #N`), majd `start`. A draft PR lépteti In progressre az issue-t; a `start` ezt visszaolvassa, és ha nem váltott, maga állítja át, a szülő issue-val együtt ([manage.md](manage.md#indítás-visszaolvasása-start)).
4. In progress csak az, amin valóban folyik munka. Ha egy munka leáll, az issue visszakerül (`draft`, vagy a PR lezárásával a GitHub lépteti vissza).
5. Ha a user a függőségi gráfot kéri, a [manage.md](manage.md#függőségi-hibák-problems) nyers lekérdezésének kimenetéből rajzolod ki mermaid ábrában (a Draft issue-k tartalma nélkül). Ha HTML-ben kéri, vagy több issue-t terveztek, a gráfot a `graph-json` és a `graph-html` készíti el ([manage.md](manage.md#végrehajtási-gráf-graph-json-graph-html)).
6. Indítás után a `problems` jelzi, ha egy elindult issue-nak mégis van nyitott blokkolója, vagy egy szülő nem lépett In progressre.

## Végrehajtás

1. The work begins with a web search, before the first edit ([step 5 of SKILL.md](../SKILL.md)). A munka az issue szövegét követi. What the user asked for changes only by a decision of the user: without one, ask, and leave the scope and the criteria as they are. Ha munka közben bármi eltér (például döntés, bontás, blokkoló, halasztás vagy a munka közben talált hiba miatt), ugyanabban a lépésben javítod az issue-t, a kritériumait és a bontását is, kommentben leírod, mi változott, miért, és ki döntötte el, és újra megvizsgálod a függőségét ([manage.md](manage.md#dependencies-what-an-issue-waits-for-and-what-waits-for-it)).
2. **Ami az issue munkája közben derül ki, abba az issue-ba tartozik.** Egy regresszió vagy hiba ugyanabban az issue-ban és PR-ben javul; kerülőút nincs. A defect whose repair cannot go into the same pull request gets an issue at once, with its proof and with the reason why it cannot go in, or goes into an open one that fits ([item 4 above](#az-issue-előkészítése)).
3. Az elfogadási kritériumot nem gyengíted és nem írod át azért, hogy egy részleges megvalósítás átmenjen.
4. Egy futás jelentésének el nem végzett és nem ellenőrzött pontjai kommentként az issue-ba kerülnek.

## Ha az ágens elakad

1. **First a new web search,** with other words than before, also in the source and the issues of the tool that the work builds on. The same search comes before a third repair when the second repair of the same defect has failed. What was searched and found goes into the issue or the pull request. Then a trial, where it can decide ([step 6 of SKILL.md](../SKILL.md)).
2. **Utána az advisor.** Ha a munkában van tanácsadó ágens (advisor), az dönt mindenben, ami a meglévő szabályokból, döntésekből és az issue szövegéből eldönthető. A tulajdonosnak feltett kérdés előtt az ágens a korábbi beszélgetésekben is megkeresi, nem válaszolt-e már rá.
3. **Ami így sem dönthető el, vagy ha nincs advisor, rögtön az issue-ba kerül:** a számozott kérdések a PR-be, PR nélkül az issue-ba, utána `needs-human` ([rules.md](rules.md#ha-az-ágens-elakad)).
4. Ha a user munka közben más módot kér (például minden kérdés rögtön hozzá menjen), azt követed, és a `settings` paranccsal az issue-ba írod (`stuck=issue`).

## PR, review és merge

1. **A pull request gets its one review while it is a draft:** a run of `code-review` with `--fix`, as "The review" of the skill `pull-requests` says. It repairs what it finds in the same pull request, and no second review follows.
2. When every finding of the review is closed, `gh pr ready` starts the CI, and the issue becomes In review. When the CI is red and a file has to change, `gh pr ready --undo` takes the pull request back to a draft, and the issue back to In progress, until it is repaired and its tests are green.
3. **A merge-et az ágens végzi a review és a zöld CI után**, a repó saját merge-szabályai szerint, és nem vár a userre. Ha a user mást kér (például ő mergel), azt követed, és a `settings` paranccsal az issue-ba írod (`merge=user`); merge előtt a `settings` kiolvasásával nézed meg.
4. Egy kész PR nem áll órákig: ha a merge a usertől függ, a `needs-human` jelzi.

## Lezárás

1. A merge lezárja az issue-t, a státusza Done.
2. Előtte minden elfogadási kritériumot csak a bizonyítékával pipálsz be (parancs, teszt, képernyőkép), és kommentben rögzíted az elvégzett munkát, a teszteredményeket és a kritériumok teljesülését.
3. Egy issue csak akkor zárható le, ha minden kritériuma teljesült. **A hátrasorolás nem lezárás:** a későbbre tett rész nyitott munka marad a saját issue-jában.
4. A szülő akkor zárul, amikor minden sub-issue-ja lezárult, és a saját kritériumai teljesülnek; a `problems` jelzi a nyitva maradt szülőt.
5. Lezáráskor az issue szövege és a dokumentáció azt mondja, amit a mergelt kód csinál.
6. A lezárt issue-k helyi pid fájljait a `pid-delete --closed` törli.

## Ha a user mást kér

A user bármelyik lépésnél kérhet más szabályt egy issue-ra (például ő mergel, vagy elakadáskor rögtön kérdezzen az ágens). Az ágens ezt követi, és a `settings` paranccsal az issue megjelölt beállításkommentjébe írja, hogy egy másik session vagy gép is lássa ([manage.md](manage.md#issue-nkénti-beállítás-settings)). Az issue-ra vonatkozó beállítást minden lépés előtt a `settings` kiolvasásával nézed meg.
