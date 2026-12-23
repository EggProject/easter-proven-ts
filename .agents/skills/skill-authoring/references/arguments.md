# A skill paraméterei

Mikor kap egy skill paramétert, hogyan kell megírni, mire kell vigyázni, és mit ellenőriz a `skill-lint`. A Claude Code viselkedését a 2.1.353-as verzió dokumentációja és a 2026 második félévi források adják (lásd Források).

## Mikor kap paramétert a skill

1. Paramétert kap minden művelet, amelyet a user név szerint, célzott bemenettel indít (alparancs, repo, issue-szám, fájl), akkor is, ha a skillt máskor a modell magától tölti be: `$ARGUMENTS` a törzsbe, mellé pedig a parancs alakja (például `/skill-név <parancs> [kapcsolók]`). Sem `argument-hint` (se legfelső szinten, se a `metadata:` alatt), sem `arguments` kulcs nem kerül a frontmatterbe. Az ok a Más harnessek szakaszban áll. Példa: `/code-review high --fix`, `/github-issue-flow install --repo OWNER/REPO`.
2. Nem kap paramétert a tiszta tudás- vagy szabályskill.
3. A `disable-model-invocation: true` csak a user kérésére kerül a skillbe. Ha valahol nagyon szükséges, alskill készül, de csak ha szükséges, mert növeli a skillek számát.
4. Ha az argumentum üres, vagy szó szerint `$ARGUMENTS` maradt (Codex, agy), az ágens a user üzenetéből veszi a bemenetet, vagy rákérdez. Argumentum soha nem kerül `` !`parancs` `` sorba.

Az ágens ez alapján dönt skill írásakor és felülvizsgálati módban, a `skill-lint` pedig jelzi az eltérést (lásd A skill-lint szabályai).

## Hogyan kell megírni

- **Parancsalak a törzsben, a `$ARGUMENTS` mellett.** A törzsben így áll:

  ```markdown
  Indítás: `/skill-név <parancs> [kapcsolók]`. A bemenet: $ARGUMENTS
  ```

  A frontmatterbe nem kerül `argument-hint`. A Claude Code dokumentációja szerint ez csak a `/` menü automatikus kiegészítésében látszó tipp („Hint shown during autocomplete to indicate expected arguments”), a modellhez nem jut el, így elhagyásával a modell semmit nem veszít. Legfelső szinten a claude.ai feltöltés és a Skills API hibával áll le tőle, a `metadata:` alatt pedig a dokumentáció tiltja, és a Claude Code ott nem is olvassa (lásd Más harnessek).
- **`$ARGUMENTS` egyszer a törzsben,** ott, ahová a bemenet kerül. A Claude Code ezt a `/skill-név` után beírt teljes szövegre cseréli, ahogy a user beírta. Van indexelt alak is (`$ARGUMENTS[N]` és a rövid `$N`, 0-tól számolva, shell-szerű idézéssel, így a `"hello world"` egy argumentum), és név szerinti (`$name`, a legfelső szintű `arguments` kulcs listájából, sorrendben). A szabály a `$ARGUMENTS` alakot kéri, mert az a kapcsolókat is változatlanul viszi, és nem kell hozzá az `arguments` kulcs, amely nem része a specifikációnak.
- **Ha egyik helyőrző sem kapja meg az argumentumot,** a Claude Code a skill végére fűzi `ARGUMENTS: <érték>` sorként.
- **Hiányzó argumentum:** az indexelt helyőrző (`$1`, `$ARGUMENTS[1]`) szó szerint megmarad, a név szerinti üres lesz, a `$ARGUMENTS` üres lesz.
- **Szkriptes skill:** a törzs azt mondja, hogy az ágens a `$ARGUMENTS` szövegét változatlanul adja a skill saját szkriptjének, a szokásos Bash-hívással (például `node scripts/<szkript>.mjs` után), és a kapcsolókat a szkript parancssori elemzője olvassa. Ez következtetés a dokumentált viselkedésből, nem dokumentált minta: a 2026 második félévi forrásokban nincs kifejezett szabály a `--név érték` alakú argumentumokra.
- **Üres vagy szó szerinti `$ARGUMENTS`:** a törzs kimondja, hogy ilyenkor az ágens a user üzenetéből veszi a bemenetet, vagy rákérdez (a trailofbits code-improver mintája a usethisskill szerint). Így a skill akkor is működik, ha a modell magától tölti be, vagy ha egy másik harness olvassa.
- **A token említése a SKILL.md-ben:** ha a SKILL.md a tokenről beszél, és nem használja, `\$ARGUMENTS` alakban írja. Ezt a harness szó szerinti `$ARGUMENTS` tokenként adja át, és a linter sem veszi helyőrzőnek.

## Biztonsági szabályok

- **Argumentum soha nem kerül `!` sorba.** A `` !`parancs` `` sorban és a ```` ```! ```` blokkban a Claude Code a shell futása előtt, idézés nélkül helyettesíti be az argumentumot, így a `/skill "12; echo hello"` hívás egy második parancsot is lefuttat. Az inline alakot csak akkor futtatja, ha a `!` a sor elején vagy közvetlenül szóköz után áll (a `` KEY=!`cmd` `` szó szerint marad). Helyette az ágens kapja meg az argumentumot a szövegben, és ő futtatja a parancsot, a szokásos engedélykérés mellett. Ha a parancsnak betöltéskor kell futnia, a skill mappájában lévő szkript ellenőrzi az értéket.
- **`$` és számjegy elé egy fordított perjel.** Argumentumot váró skillben a SKILL.md törzsének bármely `$` és számjegy párosa (ár, `Usage: $0`, SQL `$1`) argumentumra cserélődik. A szó szerinti alak `\$1`, `\$1.00`. Csak egyetlen, közvetlenül előtte álló fordított perjel véd: a dupla (`\\$1`) mindkét perjelet meghagyja, és a `$1` mégis kicserélődik.

## Más harnessek

A Codex, az OpenCode, a pi, a Cursor és a Grok Build skilljeiben nincs `$ARGUMENTS` helyőrző, és az Agent Skills specifikáció sem ad argumentummechanizmust: a skill neve után írt szöveg egyszerűen az üzenettel együtt érkezik. Ezért marad ott a `$ARGUMENTS` szó szerint, és ezért kell a 4. pont szerinti tartalék. Az `argument-hint` és az `arguments` nem része a specifikációnak. A Claude Code skills dokumentációja szerint a claude.ai feltöltés, a Skills API és a `package_skill.py` csomagolás csak a `name`, `description`, `license`, `compatibility`, `metadata` és `allowed-tools` mezőt engedi, és „If you include any field the spec doesn't allow, packaging or upload fails with a hard error instead of ignoring the field”, például „Unexpected key(s) in SKILL.md frontmatter: argument-hint. Allowed properties are: allowed-tools, compatibility, description, license, metadata, name”. A `metadata` ugyan specifikációs mező („Clients can use this to store additional properties not defined by the Agent Skills spec”, Agent Skills specifikáció), de a Claude Code dokumentációja szerint „Claude Code doesn't act on its contents” és „Don't reuse frontmatter field names such as `paths` as keys”, az `argument-hint` pedig frontmatter-mezőnév. Ezért a `metadata:` alá sem kerül, és az `argument-hint` egy hordozható skillben sehol nem áll helyesen. A parancsalakot a törzs mondja ki a `$ARGUMENTS` mellett, ez minden harnessben olvasható, és a `$ARGUMENTS` a Claude Code-ban helyettesítődik, más harnessben a 4. pont szerinti tartalék veszi át.

## A skill-lint szabályai

Mind a három csak a SKILL.md-t olvassa, és sorszámot ad.

- **`non-portable-argument-key`:** legfelső szintű `argument-hint` vagy `arguments` kulcs (sima vagy idézőjeles kulcsként) a frontmatterben, mert a specifikáció hat mezőjén kívül esik, és ezzel a claude.ai feltöltés és a Skills API hibával áll le. Ugyanez a szabály jelzi az `argument-hint` kulcsot a legfelső szintű `metadata:` blokk közvetlen gyerekeként, mert frontmatter-mezőnevet használ újra kulcsként, amit a dokumentáció tilt. Az üzenet megadja az okot, és azt kéri, hogy a skill a parancsalakot a törzsben, a `$ARGUMENTS` mellett írja le. A mélyebbre tett és a flow mapben (`metadata: {argument-hint: x}`) álló hintet, és a specifikáción kívüli többi kulcsot nem ellenőrzi.
- **`argument-in-shell-line`:** argumentum-helyőrző (`$ARGUMENTS`, `$ARGUMENTS[N]`, `$` és számjegy, vagy az `arguments` kulcsban felsorolt `$name`) egy olyan inline `` !`...` `` sorban, amelynek `!` jele a sor elején vagy szóköz után áll, vagy egy ```` ```! ```` blokkban.
- **`unescaped-dollar-digit`:** argumentumot váró skillben (escape nélküli `$ARGUMENTS` vagy `$ARGUMENTS[N]` a törzsben, vagy a frontmatterben egy kulcs, amelyet a `non-portable-argument-key` jelez) egy `$` és számjegy, amely előtt nem pontosan egy fordított perjel áll, a SKILL.md törzsében. A frontmattert nem olvassa, mert a Claude Code csak a skill tartalmában, a frontmatter utáni Markdownban helyettesít argumentumot.

A két helyőrző-szabályban a pontosan egy fordított perjellel kezdődő helyőrző (`\$1`, `\$ARGUMENTS`) szó szerinti szöveg.

## Ellenőrizetlen állítások

Ezekre csak egy független megerősítés van (a changelog mellett csak a harnessnotes), ezért ellenőrizetlenek:

- A 2.1.347 óta a `$N` egy számjegyet vesz (a 10-es indexhez `$ARGUMENTS[10]` kell), és a 2.1.348 óta az egy vagy két nagybetű utáni `$N` (`ID$1`) szó szerint marad.
- A 2.1.301 óta csak az első 64 argumentumnév töltődik ki, nevenként legfeljebb 64 karakter.

## Források

| Forrás | URL | Dátum |
|---|---|---|
| Claude Code skills dokumentáció („Pass arguments to skills”, „Available string substitutions”, „Inject dynamic context”, a frontmatter-táblázat `argument-hint` és `metadata` sora, „Using skill frontmatter outside Claude Code”) | https://code.claude.com/docs/en/skills | a 2.1.353-as changeloggal (2026-12-18) egyező build |
| Claude Code changelog (2.1.301, 2.1.347, 2.1.348) | https://github.com/anthropics/claude-code/blob/main/CHANGELOG.md | 2026-10-15, 2026-12-14, 2026-12-15 |
| Use This Skill: skill arguments | https://usethisskill.com/guides/skill-arguments | 2026-11-27 |
| rulestack, 12 mért futás | https://dev.to/rulestack/claude-code-skill-arguments-across-12-runs-what-arguments-0-and-argument-hint-actually-put-in-1881 | 2026-09-30 |
| AgentsCamp: SKILL.md reference | https://agentscamp.com/guides/skills/skill-md-reference | 2026-11-27 |
| Scalably: Claude Code commands | https://scalably.io/blog/claude-code-commands | 2026-08-14 |
| Harness Notes: skill invocation | https://harnessnotes.com/skills/invocation | 2026-12-16 |
| PreSkillShellCommand hook (Nardit) | https://max.nardit.com/articles/claude-code-preskillshellcommand-hook | 2026-11-26 |
| AsItIs: sec-skill-arg-injection | https://asitis.app/rules/sec-skill-arg-injection | 2026-10-15 |
| Steve Kinney: skill configuration | https://stevekinney.com/courses/agentic-engineering-playbook/skill-configuration | 2026-12-08 |
| Agent Skills specifikáció (Frontmatter, `metadata` field) | https://agentskills.io/specification | 2026-12-19-én olvasva |
| agentskills/agentskills #105 | https://github.com/agentskills/agentskills/issues/105 | 2026-11-07 (frissítve) |
