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

## Eljárás

```mermaid
flowchart TD
    A["Brief írása"] --> AD{"A brief a --cd-n kívüli fájlt olvastat vagy futtat?"}
    AD -->|igen| AE["--add-dir a relay indításakor, abszolút útvonalak a parancsokban"]
    AD -->|nem| B["Minden parancs benne van az engedélylistában?"]
    AE --> B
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
2. **A brief parancsai.** Minden Acceptance parancs és minden parancs, amelyet a brief a modellre bíz, illeszkedjen
   egy szabályra. A briefbe beírod, melyik parancsok futhatnak, és hogy minden más leállítja a futást. Amit a modell
   keresésre használna (`rg`, `find`, `node -e`), azt helyettesíted: megadod a pontos fájlt és sorszámot, vagy a
   megengedett `grep` és `sed -n` parancsot.
   - **Fájl a munkaterületen kívül:** ha a brief egy `--cd`-n kívüli fájlt olvastat vagy futtat (például egy
     ellenőrző szkriptet a scratchpadből), a relay-t a mappa `--add-dir <mappa>` kapcsolójával indítod (ismételhető).
     Mérve: így az agy a kívüli fájlt elutasítás nélkül olvasta. A briefben minden parancs abszolút útvonalat kap,
     mert a parancs munkakönyvtára a hozzáadott mappa lehet.
3. **Csővezeték és összefűzés:** a lista regex-szabályai kizárják a `;`, `&`, `|`, `$`, backtick, `<`, `>` jeleket és
   az újsort, ezért egy `|`, `&&`, átirányítás vagy `<( )` tartalmú parancsot az agy elutasít. Egy ellenőrzés egy
   sima parancs. A csővezetékes ellenőrzéseket a reviewnál te futtatod.
4. **A lista bővítése** csak a tulajdonos jóváhagyásával történik. Előtte mentést készítesz a fájlról
   (`settings.json.bak-<dátum>-<ok>`), és pontos regexet veszel fel, például
   `command(regex:^pnpm (test|typecheck|lint)(:[a-z0-9-]+)?$)`, nem egy egész parancs minden alakját.
5. **Futásonkénti szabályok:** az `agy --settings '<json>'` csak az adott futásra ad beállítást, mentés nélkül.
   Fejetlen módban működik (mérve: egy `{"permissions":{"allow":["command(regex:^pnpm --version$)"]}}` szabállyal a
   `pnpm --version` lefutott, nélküle az agy elutasította). Az agy-delegate relay ezt a kapcsolót nem adja tovább,
   ezért relay-jel csak az élő lista számít.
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

- **Csendes leállás:** egy elutasított parancs után a futás kb. 2 perc alatt, szerkesztés nélkül véget ér, és a
  relay `failed` állapotot ír. Ha a brief nem nevezi meg a megengedett parancsokat, a modell keresgélni kezd, és az
  első `rg` vagy `node -e` hívásnál leáll. Ezért a típusfájlok útvonalát és sorszámát a briefbe írod.
- **Csendes leállás `completed` állapottal:** az újabb agy (1.5.x) az első elutasított parancsnál befejezi a kört.
  Az agy-delegate 0.5.0 relay-e ezt az `agy.log`-ból felismeri: `failed` állapotot és `deniedTool` mezőt ír. Egy
  régebbi relay `completed` állapotot és 0-s kilépési kódot ír, üres `touchedFiles` listával, és egyedül az
  `agy.log` „Print mode: soft-denying tool confirmation” sora mutatja az elutasítást. Ezért egy `completed` futás
  után is megnézed az `agy.log`-ot, mielőtt a diffet reviewznád.
- **Kvóta miatt álló futás:** ha az `agy.log` `RESOURCE_EXHAUSTED` sort ír, a futás áll, és a relay nem jelez.
  Ezért a háttérben futó relay mellett egy Monitor figyeli az `agy.log`-ot erre a sorra.
- **Tiltott jel idézőjelben:** a 3. lépés jelei (például a `$`) idézőjelen belül is elutasítást okoznak. Ha egy
  argumentumhoz ilyen jel kell, egy node szkript indítja a parancsot argumentumtömbbel, és a modell csak a
  `node <szkript>` parancsot futtatja.
- **Lejáró figyelő:** egy hosszú futás alatt az `agy.log` figyelője lejár, mielőtt a relay kilép. Lejáratkor
  újraindítod, különben a futás vége vagy egy elakadás jelzés nélkül marad.
- **Felhalmozódó figyelők:** a `tail -F` magától nem lép ki, ezért egy futás figyelője a futás vége után is megy
  a lejáratáig. A relay kilépésekor a futás figyelőjét azonnal leállítod, különben a lezárt futások figyelői
  felhalmozódnak.
- **A `--dangerously-skip-permissions`** minden eszközhasználatot jóváhagy, nem csak a worktree-ben. A tulajdonos
  kifejezett engedélye nélkül nem használod, és előbb a lista pontos bővítését vagy a brief szűkítését ajánlod.
- **Egy grep-ellenőrzés hamis találata:** egy `grep -n "<minta>"` ellenőrzés a fájl meglévő, a feladattól független
  soraira is illeszkedhet. A mintát úgy választod, hogy csak az érintett sort fogja meg.
- **Fájl a munkaterületen kívül, `--add-dir` nélkül:** egy `--cd`-n kívüli fájl olvasását az agy fejetlen módban
  elutasítja (`soft-denying tool confirmation "ReadFile"`), és a futás szerkesztés nélkül véget ér. Ezért a mappa a
  relay `--add-dir` kapcsolójával kerül a futásba, nem a worktree egy ignorált mappájába másolva.
- **Munkakönyvtár `--add-dir` mellett:** a parancs a hozzáadott mappában futhat, nem a `--cd`-ben, így egy relatív
  útvonal (`npm --prefix sub test`) rossz helyre mutat, és a parancs „ENOENT” hibát ad. Ezért a briefben minden
  parancs abszolút útvonalat kap.
- **A hook szövege is bekerül:** a munkamenet hookjainak kiegészítő szövege az agy beszélgetésébe is bekerülhet. Ez
  nem a brief része, a modell jelentésében figyelmen kívül hagyod.

## Ellenőrzés

- Indítás előtt a brief minden parancsa illeszkedik egy szabályra a naplóban látott listából.
- Minden `--cd`-n kívüli mappa, amelyet a brief megnevez, `--add-dir`-rel szerepel a relay indító parancsában.
- Egy elutasított futás után a beszélgetés adatbázisából kiolvastad a parancsot, és a következő brief azt
  helyettesíti vagy kiveszi.
- A lista bővítése után a diff csak az új sorokat mutatja a mentéshez képest.
