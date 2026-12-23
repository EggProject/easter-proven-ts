---
name: wiki
description: >-
  A projekt GitHub wikijének írása és karbantartása: mikor kell oldalt írni
  vagy módosítani, hol vannak az oldalak, milyen a szövegük, hogyan zajlik a kötelező két független review, és hogyan
  kerül ki a wiki. A kódról szóló tudás kötelező helye a wiki.
  Akkor töltődik be, ha egy változás a működést, egy hibakódot, egy hibaüzenetet, egy beállítást vagy egy ismert korlátot
  érint, ha a kód belső működéséről kell leírni vagy megkeresni valamit, ha a `docs/wiki/` egy fájlja készül vagy
  változik, vagy ha a wikiről van szó („írd meg a wikit”, „frissítsd a wikit”, „új wikioldal”, „nézd át a wikioldalt”,
  „hibás a wiki”, „update the wiki”).
---
# Wiki írása

## Mikor használd

- A kódot módosítod, vagy tudni akarod, hogyan működik: a Home oldal táblázatából megnyitod a részről szóló oldalt, és a munka előtt elolvasod.
- Egy változás után mást csinál a kód, mint amit egy wikioldal állít: új vagy megszűnt hibakód, más hibaüzenet, más beállítás, bezárt vagy felfedezett korlát.
- A kód belső működése változik ott, ahol egy oldal leírja, vagy olyan tény derül ki róla, amelyre a kódot módosító következő ágensnek szüksége van.
- Új oldal kell, vagy egy oldal hibás, hiányos vagy érthetetlen.
- Egy wikit érintő pull requestet kell átnézni ([references/review.md](references/review.md)).

Nem kell oldalt írni, ha a változás kívülről nem látszik, és egy oldal sem írja le, amit érint (átnevezés, belső átalakítás, teszt).

## Alapszabályok

1. **A wiki használata kötelező, és itt van a kódról szóló tudás:** hogyan működik a kód, miért így, és mi romlik el, ha megváltozik. Aki a kódot módosítja, előbb elolvassa a részről szóló oldalt, és amit megtud, oda írja.
2. **Az olvasó egy AI ágens,** amely az ellenőrzött kódot írja vagy javítja, vagy magának az eszköznek a kódján dolgozik. Hibakóddal vagy konkrét kérdéssel érkezik, és egyetlen oldalt olvas el. Ezért minden oldal önmagában érthető, és ember is el tudja olvasni.
3. **Egy forrás van: a repository `docs/wiki/` mappája.** A GitHub wiki ennek a kiadott képe. A wikin kézzel senki nem szerkeszt: a következő kiadás felülírja.
4. **Nincs másolat.** Amit a repository egy másik fájlja már leír, arra az oldal linkel. Ha egy meglévő szakaszból oldal lesz, ugyanabban a commitban a szakasz helyére link kerül.
5. **A kóddal együtt változik.** Aki a működést megváltoztatja, ugyanabban a pull requestben írja át az oldalt. Az oldal azt írja le, ami ma igaz; a hiányt mai korlátként nevezi meg, ígéret nélkül.
6. **Minden változás két független review után kerül ki,** kivétel nélkül (lásd Eljárás).

## Eljárás

```mermaid
flowchart TD
    O["A részről szóló oldal elolvasása a munka előtt"] --> A
    A["A működés vagy egy oldal változik"] --> B["A kód, a tesztek és egy valódi futás elolvasása"]
    B --> C["Az oldal megírása a docs/wiki mappában"]
    C --> D["Gépi ellenőrzés: szöveg, linkek, ábrák, formázás"]
    D --> E{"Hibát jelez?"}
    E -->|igen| C
    E -->|nem| F["Commit és pull request"]
    F --> G["Két független reviewer ugyanazon a commiton: igazság és szöveg"]
    G --> H{"Mindkettő elfogadta?"}
    H -->|nem| I["Javítás bizonyítékkal, új commit"]
    I --> D
    H -->|igen| J["Mindkét ítélet a commit hashével a pull requestben"]
    J --> K{"Változott valami az ítélet óta?"}
    K -->|igen| D
    K -->|nem| L["Merge"]
    L --> M(["A workflow kiadja a wikit"])
```

1. **Forrás.** Elolvasod azt a kódot és azokat a teszteket, amelyekről az oldal állít valamit. Egy leírás (README, komment, régi oldal) nem bizonyíték: elavulhatott.
2. **Példa.** A példa szó szerinti részlet egy tesztből vagy példaprojektből, és az oldal arra linkel, mert azt a CI minden futáskor ellenőrzi. Ha nincs megfelelő, előbb teszt készül belőle: egy hibás változat a teljes várt üzenettel és egy helyes, amely hiba nélkül átmegy. Az oldalon álló hibaüzenet a tesztben várt szöveg részlete, amelyet egy valódi futás írt ki.
3. **Írás** a „Az oldal felépítése” és a „A szöveg szabályai” szerint. Az oldal neve a fájlnév, kötőjellel a szóköz helyén. Új oldal az oldalsávba (`_Sidebar.md`) is bekerül.
4. **Linkek.** Másik oldalra és a repository fájljára is teljes URL mutat (`https://github.com/<owner>/<repo>/wiki/<Oldal>`, `https://github.com/<owner>/<repo>/blob/<alapbranch>/<fájl>`), mert a GitHub ezt a formát dokumentálja, és ez a repositoryban olvasva is működik.
5. **Gépi ellenőrzés:** lásd Ellenőrzés.
6. **Két review.** Két friss ágens indul, akik az oldalból semmit nem írtak, és egymás ítéletét nem látják. Az egyik az igazságot, a másik a szöveget nézi, a [references/review.md](references/review.md) megbízásával.
7. **Az ítéletek** a pull requestbe kerülnek a merge előtt, a teljes commit hash-sel. Az ítélet csak arra a commitra szól: ha utána bármi változik a `docs/wiki/` mappában, mindkét review újra kell, friss reviewerekkel.
8. **Kiadás.** A merge után a wikit kiadó workflow a wiki teljes tartalmát a mappa tartalmára cseréli.

## Az oldal felépítése

- Az első mondat megmondja, milyen kérdésre válaszol az oldal.
- Egy hibakód szakasza ebben a sorrendben áll: a pontos kód és a jelentése, mikor jelenik meg, a legkisebb hibás kód, a valódi üzenet, a legkisebb helyes kód, mit nem szabad tenni az elhallgattatásához (típus gyengítése, kizárás, cast), a forrás linkje. Ahol az ok és a javítás egy-egy sor, ott elég egy táblázatsor a két teszt linkjével.
- Egy oldal, amely az eszköz saját kódjáról szól, megnevezi a fájlt és a függvényt, az okot, és azt a tesztet, amely elbukik, ha a leírt viselkedés elromlik.
- Minden oldal linkel arra a fájlra, amely a leírtakat megvalósítja vagy teszteli.
- A kezdőlap teteje, az oldalsáv és a lábléc egy sorban megmondja, hogy az olvasó egy AI ágens, amely az ellenőrzött kódot írja vagy javítja, vagy az eszköz kódján dolgozik. A kezdőlap minden oldalhoz megmondja, mikor kell megnyitni.
- Egy javítási út vége mindig megengedi a megállást: ha nincs javítás, a build piros marad, és az ágens jelenti, mit próbált.
- Ahol folyamat, döntés vagy sorrend szerepel, ott Mermaid ábra is áll.

## A szöveg szabályai

A wiki angol. A szabályok a gépi töltelékszöveg ismert jegyeit tiltják ([Wikipedia: Signs of AI writing](https://en.wikipedia.org/wiki/Wikipedia:Signs_of_AI_writing), [Kobak és társai a gyanúsan elszaporodott szavakról](https://arxiv.org/abs/2406.07016), [Google: Voice and tone](https://developers.google.com/style/tone), [Microsoft: Use simple words, concise sentences](https://learn.microsoft.com/en-us/style-guide/word-choice/use-simple-words-concise-sentences)).

| # | Szabály | Ki ellenőrzi |
|---|---|---|
| 1 | Minden mondat tényt, utasítást vagy okot közöl. Ami kihúzható veszteség nélkül, az kimarad. | reviewer; a töltelékszavakat a szkript |
| 2 | Nincs dicséret és felnagyító szó: a szöveg azt írja le, mit csinál az eszköz. | szkript és reviewer |
| 3 | Nincs felvezetés és összefoglalás, amely a szomszédos szöveget ismétli. | reviewer |
| 4 | Nincs olyan tagadás, amelynek a pozitív felét senki nem állította („not only X but Y”). | szkript és reviewer |
| 5 | A felsorolás annyi elemű, ahány tény van; nem egészül ki háromra. | reviewer |
| 6 | Szám vagy név áll ott, ahol „various”, „many” vagy „experts” állna. | szkript és reviewer |
| 7 | Minden állításnak forrása van a kódban, egy tesztben vagy egy futásban. Ami nem igazolt, az nem kerül az oldalra. | reviewer |
| 8 | Nincs kitalált példa, kimenet vagy szám. | reviewer |
| 9 | Egy fogalomnak egy neve van az összes oldalon. | reviewer |
| 10 | Nincs gondolatjel és felkiáltójel a prózában. | szkript |

A tiltott szavak listája egy helyen áll: [scripts/wiki-text-lint.mjs](scripts/wiki-text-lint.mjs). Ha egy reviewer visszatérő töltelékszót talál, a lista bővül, a tesztjével együtt ([scripts/test/wiki-text-lint.test.mjs](scripts/test/wiki-text-lint.test.mjs)).

## Buktatók

- **A wiki első oldala kézzel készül.** A GitHub csak az első, a felületen mentett oldal után hozza létre a wiki git-repositoryját; addig a kiadó workflow hibával leáll. Bármilyen tartalom megfelel, az első kiadás lecseréli.
- **Tiszta szkript, rossz szöveg:** a szkript csak szavakat ismer. Egy üres mondat tiltott szó nélkül is üres, ezért a szövegreview soha nem marad el.
- **Egy tiltott szó cseréje szinonimára** nem javítás: ha a mondat a szó nélkül nem mond semmit, a mondat törlendő.
- **Kimenet másik verzióból:** a megoldó által adott ellenpélda verziónként más lehet. A kimenet mindig abból a commitból való futásból jön, amelyikbe az oldal kerül.
- **Az oldal a jövőt írja le:** ha egy tervezett viselkedés kerül az oldalra, az ágens olyan kódot ír, amely ma elbukik. A terv az issue-ban marad.

## Ellenőrzés

A szövegellenőrzőt a skill mappájából futtatod, a projekt wikimappájával:

```bash
node scripts/wiki-text-lint.mjs <projekt>/docs/wiki
node --test scripts/test/     # ha a szkript vagy a szólista változott
npx --yes @mermaid-lint/cli@0.53.1 --no-semantic <projekt>/docs/wiki/*.md     # az ábrák szintaxisa
```

A projekt saját tesztje nézi a linkeket, az oldalsávot, a hibakódok teljességét, és hogy minden kódpélda és üzenet egy tesztben áll (`npm test -- scripts`), a formázást az `npm run format:check`. A munka akkor kész, ha ezek tiszták, és a pull requestben ott áll mindkét elfogadó ítélet a végső commit hashével.
