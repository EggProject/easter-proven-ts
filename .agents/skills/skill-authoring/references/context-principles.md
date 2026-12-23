# Kontextus-elvek

Hét elv az olyan útmutatók írásához, amelyeket egy agent olvas (skillek, a munkaterület utasításfájljai, referenciák, sablonok). Az írás és a patch-elés ezeket követi. Az számít, hogy egy szövegrész megsérti-e az elvet, nem az, hogy szerepel-e benne egy árulkodó szó.

| # | Elv | Sérül, ha |
|---|---|---|
| 1 | Mérlegelés a szabályok helyett | abszolút szabály áll ott, ahol a rossz döntés nem kerül sokba |
| 2 | Interfész a példák helyett | példa magyaráz el egy paramétert, nevet vagy mezőt, amely nem beszél magáért |
| 3 | Fokozatos feltárás az előre betöltés helyett | egy mindig betöltött fájlban olyan sor áll, amelyre nem minden használatnál van szükség |
| 4 | Egy hely az ismétlés helyett | ugyanaz az utasítás több helyen áll, különösen már eltérő másolatokban |
| 5 | Memóriarendszer az útmutató fájlok helyett | dátum, döntés, előzmény vagy user-preferencia áll egy útmutató fájlban |
| 6 | Gazdag referenciák az egyszerű specifikációk helyett | szöveg ír le újra valamit, amire kód, teszt, makett vagy sablon mutathatna |
| 7 | Script a szöveges lépések helyett | ismétlődő gépi lépés, vagy scripttel lefedhető ellenőrzés vagy folyamat szöveges lépésként áll |

## Az elvek alkalmazása íráskor

1. **Mérlegelés a szabályok helyett.** Abszolút utasítást csak oda írj, ahol a hiba sokba kerül: biztonság, pénz, jóváhagyás, mentések, romboló műveletek. Ízlés vagy stílus kérdésében ne írj abszolút tiltást, és ne hagyj egymásnak ellentmondó utasításokat. Meglévő kemény szabályt soha ne lazíts.
2. **Interfész a példák helyett.** Egy jól megtervezett paraméter, név vagy mező jobban megtanítja a használatot, mint a kidolgozott példák. Ha azért kell példa, mert egy paraméter, név vagy szerkezet nem beszél magáért, előbb az interfészt tedd egyértelművé. Példát csak akkor adj, ha az interfész nem tudja hordozni a jelentést.
3. **Fokozatos feltárás az előre betöltés helyett.** Egy mindig betöltött fájl (a munkaterület utasításfájlja, a SKILL.md törzse) csak azt tartalmazza, amire minden használatnál szükség van. Az alkalmanként szükséges részlet a `references/` alá vagy egy igény szerint olvasott fájlba kerül, linkkel.
4. **Egy hely az ismétlés helyett.** Egy utasítást egy helyre írj; minden más hely csak rámutat. Ha ugyanaz az útmutatás több helyen szerepel, különösen már eltérő másolatokban, vond össze egy helyre, a többit pedig cseréld mutatóra.
5. **Memóriarendszer az útmutató fájlok helyett.** Dátum, döntés, előzmény, az, hogy ki mit mondott, és a user preferenciái nem kerülnek skillbe, utasításfájlba vagy sablonba. A memóriarendszerbe kerülnek. Az útmutató csak időtlen szabályokat tartalmaz.
6. **Gazdag referenciák az egyszerű specifikációk helyett.** Ha létezik hűbb referencia, vagy olcsón elkészíthető (kód, tesztkészlet, HTML-makett, értékelési szempontrendszer, sablon, script), mutass rá, ne írd le újra szövegben.
7. **Script a szöveges lépések helyett.** Az ismétlődő gépi lépést, és minden scripttel lefedhető ellenőrzést vagy folyamatot kötelező scripttel végezni; ne írd le szöveges lépésként, amelyet az agent kézzel hajt végre. A kód determinisztikus, a szöveget minden futás újra értelmezi. Az útmutató megnevezi a scriptet, és azt mondja, hogy futtasd le; az agent a kimenetéből ítél. Szövegben csak az marad, amit script nem tud eldönteni: mérlegelés, ízlés és szándék.
