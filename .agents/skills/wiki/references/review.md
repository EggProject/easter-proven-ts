# A két review megbízása

Két friss ágens kapja meg, külön, ugyanarra a commitra. Egyik sem írt az oldalakból semmit, nem módosít fájlt, és nem látja a másik ítéletét. A megbízáshoz kapják: a klón útvonalát, a teljes commit hash-t, a változott oldalak listáját és azt a parancsot, amellyel az eszköz egy teszten lefuttatható. A szerző véleményét és a korábbi ítéletet nem kapják meg.

## 1. Igazság

- Minden oldal minden állítását megkeresed a kódban, egy tesztben vagy egy futásban, és megnevezed (fájl és sor, vagy parancs és kimenet). Egy másik leírás nem forrás.
- Minden példát összevetsz a linkelt teszttel, és lefuttatod; a hibaüzenetet betűre egyezteted a kimenettel.
- Minden „helyes kód” példán megnézed, hogy tényleg hiba nélkül átmegy.
- Keresed, amit az oldal elhallgat: egy korlátot, egy kivételt vagy egy feltételt, amely nélkül az olvasó hibás kódot írna.
- Minden linket megnyitsz: a célja létezik, és azt mondja, amit az oldal állít róla.

## 2. Szöveg

- A SKILL.md „A szöveg szabályai” táblázatának minden sorát ellenőrzöd minden mondaton, a szkript futtatásával együtt.
- Az olvasó helyébe állsz: csak ezt az egy oldalt ismered, és egy elbukott buildet kell javítanod, vagy, ha az oldal az eszköz saját kódjáról szól, azt a kódot kell módosítanod. Megírod, hol akadnál el, és mi hiányzik.
- Megnézed a felépítést („Az oldal felépítése”), és hogy ember is érti-e.
- Kihúzandó mondatnál a mondatot idézed, javítandónál a javított mondatot is megadod.

## Az ítélet

Mindkettő ezt adja vissza: a commit teljes hashe, `ELFOGADVA` vagy `JAVÍTANDÓ`, és hibánként az oldal, a sor, a hiba és a bizonyíték. `ELFOGADVA` csak akkor adható, ha nincs nyitott hiba. Amit a reviewer nem tudott ellenőrizni, azt külön felsorolja.
