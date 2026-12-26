---
name: skill-authoring
description: >-
  A projekt skilljeinek írási szabályai: mikor kell skillt írni vagy patch-elni, a SKILL.md váza, a méret- és linkszabályok,
  a Buktatók tartalma és a kötelező linter.
  Akkor töltődik be, ha új skill készül a `.agents/skills/` alá, vagy egy meglévő skill patch-et kap
  („írj skillt”, „patch-eld a skillt”, „frissítsd a SKILL.md-t”, „vedd fel a Buktatók közé”),
  vagy ha egy megnevezett skillt a szabályok szerint kell felülvizsgálni
  („vizsgáld felül a skillt a szabályok szerint”, „nézd át a skillt a szabályok szerint”, „megfelel-e a skill a skill-authoring szabályainak”).
---
# Skill írása

## Mikor használd

- Új skill készül a `./.agents/skills/<skill-név>/SKILL.md` alá.
- Egy meglévő skill patch-et kap (user-korrekció, hiba utáni tanulság, jobb megoldás).
- Skill frontmatterét vagy segédfájljait módosítod.
- Egy megnevezett skillt a szabályok szerint felülvizsgálsz (felülvizsgálati mód): [references/review-mode.md](references/review-mode.md).

Mikor írsz új skillt, és mikor patch-elsz:

| Helyzet | Teendő |
|---|---|
| Nem triviális, várhatóan ismétlődő munkafolyamat sikerült (jellemzően 5+ tool-hívás) | Új skill |
| Hiba, recovery, majd siker | Új skill vagy patch, a „Buktatók” szakaszba írt tanulsággal |
| User-korrekció, vagy jobb megoldás egy meglévő skill használata közben | A meglévő skill patch-elése |
| Egyszerű, egylépéses vagy egyszeri feladat | Semmi |

## Eljárás

```mermaid
flowchart TD
    A{"Új skill, patch vagy felülvizsgálat?"} -->|új skill| B["SKILL.md a vázból"]
    A -->|patch| C["Csak a változott rész cseréje, Buktatók-bejegyzés csak a 6. pont szerint"]
    A -->|felülvizsgálat| R(["Felülvizsgálati mód: references/review-mode.md"])
    B --> D["Anthropic-szabályok és a hét kontextus-elv"]
    C --> D
    D --> E{"A folyamat elágazik, visszalép vagy emberre vár?"}
    E -->|igen| F["Mermaid ábra készül vagy frissül"]
    E -->|nem| G["skill-lint, text-lint és mermaid-lint"]
    F --> G
    G --> H{"Hibát jelez?"}
    H -->|igen| I["A jelzett pont javítása"]
    I --> G
    H -->|nem| J(["Kész"])
```

1. A SKILL.md ebből a vázból indul:

   ```markdown
   ---
   name: skill-nev
   description: Mit csinál, elöl a fő használati esettel. Akkor töltődik be, ha ... (konkrét triggerek).
   ---
   # Skill neve

   ## Mikor használd
   ## Eljárás
   ## Buktatók
   ## Ellenőrzés
   ```

2. Az Anthropic és az Agent Skills dokumentációja szerint ([Skill authoring best practices](https://platform.claude.com/docs/en/agents-and-tools/agent-skills/best-practices), [Claude Code skills](https://code.claude.com/docs/en/skills), [Agent Skills specifikáció](https://agentskills.io/specification)):
   - A `description` legfeljebb 1024 karakter (a best practices szerint „Maximum 1,024 characters”, a specifikáció szerint „Must be 1-1024 characters”). A `skill-lint` `description-too-long` szabálya jelzi, ha a YAML-ként beolvasott érték hosszabb. Nem olvassa be a horgonyt (`&`), a taget (`!`), az aliast (`*`) és a flow listát vagy mapet (`[ ]`, `{ }`): az ilyen értéket úgy számolja, ahogy le van írva. Az idézőjeles kulcsot (`"description": x`) és a kettőspont előtti szóközt (`description : x`) sem olvassa be: ilyenkor az értéket üresnek veszi, és nem jelez. A többi, ritkább eltérést a [scripts/skill-lint.mjs](scripts/skill-lint.mjs) fejkommentje sorolja fel.
   - A `description` harmadik személyben áll: mit csinál, és mikor töltődik be („Akkor töltődik be, ha ...”), soha nem második személyben („használd”, „töltsd be”, „írsz”). A best practices szerint: „Always write in third person. The description is injected into the system prompt, and inconsistent point-of-view can cause discovery problems.”
   - A fő használati eset a `description` elején áll. A Claude Code a skill-listában a `description` és a `when_to_use` együttes szövegét 1536 karakternél levágja („Put the key use case first: the combined `description` and `when_to_use` text is truncated at 1,536 characters in the skill listing to reduce context usage.”; a korlátot a `skillListingMaxDescChars` beállítás adja), és ha a lista nem fér el a keretében (a modell kontextusablakának 1%-a), először a legritkábban hívott skillek leírása marad ki.
   - A SKILL.md törzse (a frontmatter utáni rész) legfeljebb 500 sor. A részletek a `references/` alá kerülnek, a SKILL.md-ből linkelve.
   - A SKILL.md törzse 5000 token alatt marad (a specifikáció ajánlása: „< 5000 tokens recommended”). Ez ajánlás: a linter nem méri, mert a tokenszám gép nélkül nem számolható pontosan.
   - A legfontosabb szabályok a SKILL.md elején állnak, mert compaction után a Claude Code minden meghívott skillből csak az első 5000 tokent csatolja vissza (összesen legfeljebb 25 000 tokent).
   - A 100 sornál hosszabb referenciafájl tetején tartalomjegyzék áll, mert előnézetnél gyakran csak a fájl eleje kerül beolvasásra.
   - Minden segédfájlra közvetlenül a SKILL.md mutat markdown-linkkel, nem egy másik segédfájl.
   - A fontos, törékeny lépés szkript (alacsony szabadságfok), nem szöveges utasítás.
   - Paramétert kap minden művelet, amelyet a user név szerint, célzott bemenettel indít (alparancs, repo, issue-szám, fájl), akkor is, ha máskor a modell tölti be magától: a törzsbe a `\$ARGUMENTS` token kerül, mellé a parancs alakja (például `/skill-név <parancs> [kapcsolók]`). Az új skillben a token fordított perjel nélkül áll; itt csak azért áll előtte, mert ez a fájl említi a tokent. Sem `argument-hint` (se legfelső szinten, se a `metadata:` alatt), sem `arguments` kulcs nem kerül a frontmatterbe, mert nem hordozható. A tiszta tudás- vagy szabályskill nem kap paramétert, a `disable-model-invocation: true` csak a user kérésére kerül a skillbe (ha nagyon szükséges, alskill készül). Ha az argumentum üres vagy szó szerint `\$ARGUMENTS` maradt, az ágens a user üzenetéből veszi a bemenetet, vagy rákérdez, és argumentum soha nem kerül `!` parancssorba. Az okok, a biztonsági szabályok és a három linterszabály (`non-portable-argument-key`, `argument-in-shell-line`, `unescaped-dollar-digit`): [references/arguments.md](references/arguments.md).
3. Írásnál és patch-nél a hét kontextus-elv szerint döntesz: [references/context-principles.md](references/context-principles.md).
4. **A skill különálló.** A SKILL.md és a segédfájljai önmagukban működnek, és más munkaterületre is átvihetők. Nem hivatkoznak a munkaterület utasításfájljára (a munkamenet elején automatikusan betöltött szabályfájlra), sem annak szakaszaira, és nem is nevezik meg: amire a skillnek szüksége van, az a skillben áll. A hivatkozás iránya mindig utasításfájl → skill, fordítva soha. A `skill-lint` `instruction-file-reference` szabálya jelzi, ha egy skill fájlja mégis megnevezi. Minden szkript, amelyet a skill futtat, a skill saját `scripts/` mappájában van, és a skill a saját mappájához képest hívja, így a skill egyetlen mappaként másolható. A `skill-lint` `outside-script-reference` szabálya jelzi, ha egy skill fájlja a mappáján kívüli szkriptet nevez meg (abszolút vagy home-útvonalon, kifelé mutató relatív útvonalon, vagy a munkaterület `.agents/` vagy `.claude/` mappájában létező fájlként). Csak POSIX útvonalakat olvas: egy backslasht tartalmazó útvonaljelöltet (például `/\.js$/`) egyáltalán nem ellenőriz. A szabály a prózát, a nyelv nélküli és a shell kódblokkot olvassa; a más nyelvű és a behúzott kódblokk egy másik rendszer példája.
5. Ha a skill olyan folyamatot vagy folyamatrészt dolgoz ki, amely elágazik, visszalép vagy emberre vár, mermaid ábrát is készítesz róla: ugyanabba a fájlba, a folyamat lépései elé. Patch-nél a lépésekkel együtt frissíted, mert az ábra és a lépések ugyanazt a folyamatot mutatják. Az egyenes lépéssor számozott lista marad, ábra nélkül.
6. Patch: csak a megváltozott részt cseréled (régi szöveg → új szöveg), nem írod újra az egészet.
   - A „Buktatók” szakaszba két esetben kerül bejegyzés: ha a patch egy hibából jön, amelyet recovery, majd siker követett, és ha a felülvizsgálati mód javította a skillt. Minden más patch, például egy user-korrekció, bejegyzés nélkül változtatja a skillt, mert ha minden patch bejegyzést kap, a skill gyorsan felduzzad.
   - A „Buktatók” szakaszba csak időtlen tanulság kerül: feltétel, teendő és ok, dátum, időpont, issue-kulcs és „ki mondta” nélkül.
   - What a patch adds is written in English, also in a skill that is written in another language. The text that already stands there keeps its language: a patch does not translate it.
7. Írás vagy javítás után lefuttatod a lintert az érintett skillen (lásd Ellenőrzés).

## Buktatók

- A `description` értéke ne legyen idézőjel nélküli sima szöveg, ha `: ` (kettőspont és szóköz) van benne, például egy idézett `KULCS: "érték"`. A Claude Code engedékeny értelmezője ezt még beolvassa, de a szigorú YAML-parserek (a Codex és az agy is ezt a mappát olvassa) nem, és ott a skill elveszhet. Hosszú vagy különleges karakteres leírásnál `description: >-` blokk-szkalárt használj, a szöveget két szóközzel behúzva.
- Ezt a hibát a skill-lint `frontmatter-plain-scalar` szabálya jelzi: idézőjel nélküli, nem blokk-szkalár frontmatter-értéket, amelyben `: ` vagy ` #` van, vagy amely YAML-jelölő karakterrel kezdődik.
- **Hivatkozás a munkaterület utasításfájljára:** egy skill, amely a szabályfájl egy szakaszára mutat, más munkaterületen nem működik, és ha a szakaszt átnevezik vagy törlik, a hivatkozás csendben elavul, a skill pedig a szabály nélkül fut tovább. Ezért a szabály szövege a skillben áll, és a skill a szabályfájlt meg sem nevezi.
- **Szkript a skill mappáján kívül:** egy skill, amely a munkaterület egy szkriptjét hívja, átmásolva nem működik, mert a szkript nem megy vele. Ezért a szkript a skill `scripts/` mappájába kerül, és a skill onnan hívja.
- **The name of a private repository in a text taken over from another workspace:** in a public repository everybody can read it, and it stays in the Git history after the repair. Before the commit, search everything that was taken over, the tables of sources and the examples too, in any letter case and with suffixes, for the names that `gh api --paginate 'user/repos?per_page=100' --jq '.[] | select(.visibility != "public") | .name'` prints, and put neutral words in the place of each real hit. The command covers every owner, but lists only what the login may see, so an empty output proves nothing. When the login cannot see the private repositories of the owner of the source, ask that owner for the names, or treat every repository name in the text as private.
- **A shell variable between two code blocks:** Claude Code runs every command in a new shell, so a variable set in one block is empty in the next, and the command can still succeed with the wrong target: `gh release create --target "$commit"` without a value makes the tag on the default branch. A later step therefore names a placeholder (`<commit>`) that the agent replaces with the printed value, and a command that cannot be taken back stands in a block of its own, after the check.
- **`SKILL.md` nevű tesztfixture:** a Codex a skill mappáján belül is rekurzívan megkeres minden `SKILL.md`-t, és mindegyiket külön skillnek veszi, a szándékosan hibásakat is. Ezért a fixture `SKILL.fixture.md` néven áll, és a teszt egy ideiglenes másolatban nevezi át `SKILL.md`-re.
- **A linter reports correct code in a text:** when `text-lint --no-placeholders` takes code of another language for a placeholder, the rule of the linter is wrong, not the text, unless a test keeps that form reported on purpose. Repair a wrong rule, with a test that fails without the repair, and leave the code as it is in both cases. When the code is rewritten until the linter is silent, the issue or the pull request no longer states the exact command or expression, and nothing reports that.
- A `mermaid-lint` 2-es kilépési kódja azt jelenti, hogy az ellenőrzés nem tudott lefutni (például az első futás kb. 180 MB-os letöltéséhez nincs hálózat). Ez nem tiszta eredmény, az ábra addig nincs ellenőrizve: elhárítod az okot, és újrafuttatod.
- **A flowchart that `mermaid-lint` accepts, but that leads past a check:** the linter reads only the syntax. When the same action stands in two nodes, the question that has to follow it is easily asked after only one of them, and an agent that follows the other path skips a check that the text demands. Let every path to an action enter the same node, or ask the question after each of them. A new node with the name of an existing one is no error either: Mermaid makes one node of the two and joins their arrows, so search the chart for the name before you use it. Then follow every path of the changed chart from its start to its end, and compare each branch with the text.
- **A „kísérleti” skill jelentése:** egy skill attól kísérleti, hogy csak a munkaterület saját skillmappájában él, és még nem emelték ki a cég közös skill-repójába (`mi-skill-*`). Ha másnak írsz egy ilyen skillről, ezt az okot adod meg, nem a tesztelés állapotát, és a skill fájljára a base branchen mutatsz, nem a pull requestre.

## Ellenőrzés

A három linter ennek a skillnek a mappájában van, ezért a parancsokat innen futtatod (a betöltéskor kiírt „Base directory”): [scripts/skill-lint.mjs](scripts/skill-lint.mjs), [scripts/text-lint.mjs](scripts/text-lint.mjs) és [scripts/mermaid-lint.mjs](scripts/mermaid-lint.mjs).

```bash
node scripts/skill-lint.mjs <a-skill-mappája>     # --json: gépi kimenet
```

Írás vagy patch után a szövegellenőrzőt is lefuttatod a skillen (gondolatjel-tilalom):

```bash
node scripts/text-lint.mjs <a-skill-mappája>
```

Az ábraellenőrzőt is lefuttatod a skillen (a mermaid ábrák szintaxisa; ha a skill egyik fájljában sem szerepel a mermaid szó, nem indít letöltést):

```bash
node scripts/mermaid-lint.mjs <a-skill-mappája>
```

Ha bármelyik hibát jelez (nem 0 a kilépési kód), javítsd a jelzett pontot, és futtasd újra, amíg tiszta nem lesz. A linter csak jelez, semmit nem ír át. Külső forrásból telepített skillt emiatt ne írj át; a külső skillek listája a [references/review-mode.md](references/review-mode.md) 3. pontjában áll.

A linterek változtatása után a tesztjeiket is lefuttatod: `node --test scripts/test/` ennek a skillnek a mappájából ([scripts/test/skill-lint.test.mjs](scripts/test/skill-lint.test.mjs), [scripts/test/text-lint.test.mjs](scripts/test/text-lint.test.mjs), [scripts/test/mermaid-lint.test.mjs](scripts/test/mermaid-lint.test.mjs)). A `scripts/test/fixtures/` tesztadat: a `skill-lint` és a `text-lint` egy mappa bejárásakor kihagyja, a `mermaid-lint` viszont ezt is ellenőrzi. A skill-lint Markdown-blokkolvasását a CommonMark referencia-implementációjából (commonmark.js 0.31.2) rögzített válaszok ellenőrzik. Az inline-olvasását (a kiemelés- és áthúzásjeleket, a kódspant nem nyitó backticket és az inline linkcélt) a micromark 4.0.3 és a GFM-áthúzás kiterjesztésének rögzített válaszai ellenőrzik; egy `~` nélküli dokumentum csak akkor kerül közéjük, ha a commonmark.js is ugyanígy olvassa. Ha az olvasás szándékosan változik, a választ a [scripts/test/support/record-markdown-blocks.mjs](scripts/test/support/record-markdown-blocks.mjs) és a [scripts/test/support/record-inline-markup.mjs](scripts/test/support/record-inline-markup.mjs) rögzíti újra egy ideiglenes mappába telepített csomagokból, és a változást át kell nézni.
