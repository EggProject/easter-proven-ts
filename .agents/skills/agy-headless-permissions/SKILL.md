---
name: agy-headless-permissions
description: >-
  Az Antigravity CLI (agy) fejetlen (print módú) futásainak engedélyei az agy-delegate relay mellett: mit enged az
  engedélylista, hogyan kell olyan briefet írni, amelynek parancsai átmennek, és hogyan derül ki, melyik parancsot
  utasította el az agy. Akkor töltődik be, mielőtt egy agy-delegate futás indul, és ha egy futás „auto-denied” hibával,
  szerkesztés nélkül áll le („a tool required the command permission that headless mode cannot prompt for”,
  „soft-denying tool confirmation”, „agy elutasította a parancsot”, „touchedFiles üres”, „miért állt le a gemini”).
---
# Az agy fejetlen futásainak engedélyei

## Mikor használd

- Egy agy-delegate briefet írsz, és az Acceptance parancsokat futtat.
- Egy agy-delegate futás üres `touchedFiles` listával ért véget: `status: failed` eredménnyel, és a `stderrTail`
  „auto-denied” üzenetet mutat, vagy `status: completed` eredménnyel, és az `agy.log` egy „soft-denying tool
  confirmation” sort tartalmaz.
- Azt kell eldönteni, hol és hogyan kap jogot egy parancs.

## Auto mód és a többi mód

Az agy-delegate 0.5.0 relay-e minden író futást Auto módban kér. Hogy a futás tényleg abban ment-e, azt a
`result.json` `agentMode` mezője mutatja (`auto`). Indítás előtt a legutóbbi futás értékéből indulsz ki; ha nincs
ilyen, a briefet az Auto mód nélküli szabályok szerint írod. Auto módban, agy 1.6.4-gyel, macOS-en mérve:

| Amit a brief kér | Eredmény Auto módban |
|---|---|
| Parancs, amely nincs az engedélylistán (`npm view`) | lefut |
| `\|`, `\|\|`, `2>/dev/null`, `$` idézőjelben | lefut |
| `--cd`-n kívüli fájl olvasása az agy fájlolvasó eszközével | lefut |
| `--cd`-n kívüli fájl olvasása paranccsal (`cat`) | „Operation not permitted”, a futás folytatódik; `--add-dir`-rel lefut |
| Írás a `--cd`-n kívülre paranccsal (`touch`) | „Operation not permitted”, a futás folytatódik |

- **Ami Auto módban is elutasítást kaphat:** egy MCP eszköz, egy `ask` vagy `deny` szabály, a `toolPermission: strict`
  beállítás, és egy parancs, amely a sandboxból kilépne, és az agy saját ellenőrzése nem engedi át.
- **Írás a `--cd`-n kívülre az agy fájlszerkesztő eszközével:** az agy változásnaplója szerint Auto módban kérdés
  nélkül megy, ha a fájl egy verziókezelt repositoryban van, vagy a változás csak új tartalmat ad hozzá. A
  `touchedFiles` ezt nem mutatja, ezért a brief megtiltja a `--cd`-n kívüli írást.
- **Az Auto mód nélküli futásra** az engedélylista érvényes: az erre szóló lépések és buktatók korábbi futásokból
  valók, és ezt a címük vagy a szövegük jelzi.
- **A relay `--read-only` kapcsolója** nem Auto módot kér, hanem a `--sandbox` mellett a
  `--dangerously-skip-permissions` kapcsolót adja át, ezért a tulajdonos kifejezett engedélye kell hozzá. Engedély
  nélkül egy review író futásként indul, a briefben szerkesztési tilalommal, tiszta munkafán, és utána a `git status`
  mutatja, hogy a munkafa nem változott.

## Eljárás

```mermaid
flowchart TD
    A["Brief írása"] --> AD{"A brief a --cd-n kívüli fájlt olvastat vagy futtat?"}
    AD -->|igen| AE["--add-dir a relay indításakor, abszolút útvonalak a parancsokban"]
    AD -->|nem| B0{"A legutóbbi futás agentMode értéke auto?"}
    B0 -->|igen| D
    B0 -->|nem| B["Minden parancs benne van az engedélylistában?"]
    AE --> B0
    B -->|igen| D["Indítás a relay-jel"]
    B -->|nem| C{"A tulajdonos jóváhagyja a lista bővítését?"}
    C -->|igen| C2["Mentés, pontos regex-szabály hozzáadása"]
    C2 --> D
    C -->|nem| C3["A parancs kikerül az Acceptance-ből, a reviewnál te futtatod"]
    C3 --> D
    D --> E{"auto-denied, vagy soft-deny sor az agy.log-ban?"}
    E -->|nem| F(["Review a szokott módon"])
    E -->|igen| G["Az elutasított parancs kiolvasása a beszélgetés adatbázisából"]
    G --> A
```

1. **Az élő engedélylista** a `~/.gemini/antigravity-cli/settings.json` fájl `permissions.allow` listája. Hogy egy
   adott telepítés melyik fájlt olvassa, azt az agy naplója mondja meg: a relay `agy.log` fájljában a
   `CLI settings initialized: permissions=&{Allow:[...]}` sor. A `~/.gemini/config/config.json` is tartalmazhat
   szabályokat (`userSettings.globalPermissionGrants.allow`), ezt ugyanebből a naplóból látod.
2. **A brief parancsai Auto mód nélkül.** Minden Acceptance parancs és minden parancs, amelyet a brief a modellre bíz,
   illeszkedjen egy szabályra. A briefbe beírod, melyik parancsok futhatnak, és hogy minden más leállítja a futást.
   Amit a modell keresésre használna, és nincs a listán, azt helyettesíted: megadod a pontos fájlt és sorszámot, vagy
   a megengedett `grep` és `sed -n` parancsot.
   - **Fájl a munkaterületen kívül:** ha a brief egy `--cd`-n kívüli fájlt olvastat vagy futtat (például egy
     ellenőrző szkriptet a scratchpadből), a relay-t a mappa `--add-dir <mappa>` kapcsolójával indítod (ismételhető).
     Mérve: így egy parancs is elolvassa a kívüli fájlt, Auto módban is. A briefben minden parancs abszolút
     útvonalat kap, mert a parancs munkakönyvtára a hozzáadott mappa lehet.
3. **Csővezeték és összefűzés Auto mód nélkül:** a lista regex-szabályai kizárják a `;`, `&`, `|`, `$`, backtick, `<`,
   `>` jeleket és az újsort, ezért egy `|`, `&&`, átirányítás vagy `<( )` tartalmú parancsot az agy a korábbi
   futásokban elutasított. Egy ellenőrzés egy sima parancs. A csővezetékes ellenőrzéseket a reviewnál te futtatod.
4. **A lista bővítése** csak a tulajdonos jóváhagyásával történik. Előtte mentést készítesz a fájlról
   (`settings.json.bak-<dátum>-<ok>`), és pontos regexet veszel fel, például
   `command(regex:^pnpm (test|typecheck|lint)(:[a-z0-9-]+)?$)`, nem egy egész parancs minden alakját.
5. **Futásonkénti szabályok:** az `agy --settings '<json>'` csak az adott futásra ad beállítást, mentés nélkül.
   Fejetlen módban működik (mérve: egy `{"permissions":{"allow":["command(regex:^pnpm --version$)"]}}` szabállyal a
   `pnpm --version` lefutott, nélküle az agy elutasította). Az agy-delegate relay ezzel a kapcsolóval csak a saját
   `agentMode` értékét adja át, a tiédet nem, ezért relay-jel a szabályok közül csak az élő lista számít.
6. **Az elutasított parancs kiolvasása.** Sem az `agy.log`, sem a stderr nem nevezi meg. A relay `result.json`
   fájljából kiveszed a `conversationId` értéket, és a beszélgetés adatbázisának legutóbbi lépéseit dekódolod:

   ```bash
   DB=~/.gemini/antigravity-cli/conversations/<conversationId>.db
   sqlite3 "$DB" 'select idx from steps order by idx desc limit 6'
   sqlite3 "$DB" "select hex(step_payload) from steps where idx=<n>" | xxd -r -p | LC_ALL=C strings -n 6
   ```

   Egy `run_command` lépés `{"CommandLine": "..."}` mezője a parancs.
7. **Modellnév:** a `--model` értéke az `agy models` listájának címkéje, és az effortot is tartalmazza (például
   `gemini-4-hydrogen-medium`). Egy modell, amely nincs a listában, ennél a fióknál nem indítható, akkor sem, ha a
   neve az agy binárisában szerepel.

## Buktatók

- **Csendes leállás Auto mód nélkül:** egy elutasított parancs után a futás kb. 2 perc alatt, szerkesztés nélkül véget
  ér, és a relay `failed` állapotot ír. Ha a brief nem nevezi meg a megengedett parancsokat, a modell keresgélni kezd,
  és az első, a listán nem szereplő parancsnál leáll. Ezért a típusfájlok útvonalát és sorszámát a briefbe írod.
- **Csendes leállás `completed` állapottal:** az újabb agy (1.5.x) az első elutasított parancsnál befejezi a kört.
  Az agy-delegate 0.5.0 relay-e ezt az `agy.log`-ból felismeri: `failed` állapotot és `deniedTool` mezőt ír. Egy
  régebbi relay `completed` állapotot és 0-s kilépési kódot ír, üres `touchedFiles` listával, és egyedül az
  `agy.log` „Print mode: soft-denying tool confirmation” sora mutatja az elutasítást. Ezért egy `completed` futás
  után is megnézed az `agy.log`-ot, mielőtt a diffet reviewznád.
- **Kvóta miatt álló futás:** ha az `agy.log` `RESOURCE_EXHAUSTED` sort ír, a futás áll, és a relay a kvótát nem
  nevezi meg: csak az időkorlátjánál lép ki (alapból 30 perc és 60 másodperc, vagy a megadott `--stall-timeout`).
  Ezért a háttérben futó relay mellett egy Monitor figyeli az `agy.log`-ot erre a sorra.
- **Tiltott jel idézőjelben, Auto mód nélkül:** a 3. lépés jelei (például a `$`) idézőjelen belül is elutasítást
  okoznak. Ha egy argumentumhoz ilyen jel kell, egy node szkript indítja a parancsot argumentumtömbbel, és a modell
  csak a `node <szkript>` parancsot futtatja.
- **Lejáró figyelő:** egy hosszú futás alatt az `agy.log` figyelője lejár, mielőtt a relay kilép. Lejáratkor
  újraindítod, különben a futás vége vagy egy elakadás jelzés nélkül marad.
- **Felhalmozódó figyelők:** a `tail -F` magától nem lép ki, ezért egy futás figyelője a futás vége után is megy
  a lejáratáig. A relay kilépésekor a futás figyelőjét azonnal leállítod, különben a lezárt futások figyelői
  felhalmozódnak.
- **A `--dangerously-skip-permissions`** minden eszközhasználatot jóváhagy, nem csak a worktree-ben. A tulajdonos
  kifejezett engedélye nélkül nem használod, és előbb a lista pontos bővítését vagy a brief szűkítését ajánlod.
- **Egy grep-ellenőrzés hamis találata:** egy `grep -n "<minta>"` ellenőrzés a fájl meglévő, a feladattól független
  soraira is illeszkedhet. A mintát úgy választod, hogy csak az érintett sort fogja meg.
- **Fájl a munkaterületen kívül, `--add-dir` nélkül:** egy `--cd`-n kívüli fájlt Auto módban egy parancs nem tud
  elolvasni (`Operation not permitted`), Auto mód nélkül pedig az agy a fájlolvasó eszközét elutasítja (`soft-denying
  tool confirmation "ReadFile"`), és a futás szerkesztés nélkül véget ér. Ezért a mappa a relay `--add-dir`
  kapcsolójával kerül a futásba, nem a worktree egy ignorált mappájába másolva.
- **Munkakönyvtár `--add-dir` mellett:** a parancs a hozzáadott mappában futhat, nem a `--cd`-ben, így egy relatív
  útvonal (`npm --prefix sub test`) rossz helyre mutat, és a parancs „ENOENT” hibát ad. Ezért a briefben minden
  parancs abszolút útvonalat kap.
- **Sok futás egyszerre:** hét egyszerre indított futásnál az első modellhívás kb. három perc múlva indult, és két
  futás a 3 perces időkorlátnál leállt, pedig ugyanazok a parancsok két futással lefutottak. Ezért egyszerre csak
  néhány futás indul, és egy `timeout` után az `agy.log`-ban megnézed, volt-e `streamGenerateContent` hívás.
- **A hook szövege is bekerül:** a munkamenet hookjainak kiegészítő szövege az agy beszélgetésébe is bekerülhet. Ez
  nem a brief része, a modell jelentésében figyelmen kívül hagyod.

## Ellenőrzés

- A futás után a `result.json` `agentMode` mezője `auto`, vagy a brief minden parancsa illeszkedik egy szabályra a
  naplóban látott listából.
- Minden `--cd`-n kívüli mappa, amelyet a brief megnevez, `--add-dir`-rel szerepel a relay indító parancsában.
- Egy elutasított futás után a beszélgetés adatbázisából kiolvastad a parancsot, és a következő brief azt
  helyettesíti vagy kiveszi.
- A lista bővítése után a diff csak az új sorokat mutatja a mentéshez képest.
