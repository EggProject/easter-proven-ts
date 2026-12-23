# Felülvizsgálati mód

Egyetlen, a tulajdonos által megnevezett skill ellenőrzése a skill-authoring minden szabálya szerint. A mód nem fut több skillen egyszerre, és nem írja át a skillt: csak azt változtatja meg, amit egy szabály megkövetel.

```mermaid
flowchart TD
    A["A tulajdonos megnevez egy skillt"] --> B["A szabályok és a skill minden fájljának elolvasása"]
    B --> C{"Külső forrásból telepített (3. pont)?"}
    C -->|nincs a listán, és az eredete kétséges| D["Kérdés a tulajdonosnak"]
    D --> C
    C -->|igen| E["Ellenőrzés szabályonként és a három linter, javítás nélkül"]
    E --> K(["Jelentés"])
    C -->|nem| F["Ellenőrzés szabályonként és a három linter"]
    F --> G{"Eltér egy szabálytól?"}
    G -->|nem| K
    G -->|igen| H["Csak a szükséges változtatás, a szabály megnevezésével, és tanulság a skill Buktatóiba"]
    H --> I["A három linter újra"]
    I --> J{"Hibát jelez?"}
    J -->|igen| H
    J -->|nem| K
```

1. A mód azon az egy skillen fut, amelyet a tulajdonos megnevez.
2. A felülvizsgálatot végző agent elolvassa a skill-authoring minden szabályát: a [SKILL.md](../SKILL.md) egészét (a frontmattert, az Eljárás pontjait, a Buktatókat és az Ellenőrzést) és a hét kontextus-elvet (a SKILL.md 3. pontja linkeli). Utána elolvassa a megnevezett skill minden fájlját.
3. Eldönti, hogy a skill külső forrásból telepített-e. Külső forrásból telepített: `vercel-*`, `shadcn`, `migrate-radix-to-base`, `web-design-guidelines`, `writing-guidelines`, `effect-ts`, `doctor-plus`, `egm` és `egm-*`. Külső skillt nem ír át, arról csak jelentést ad. Ha a skill nincs a listán, és az eredete nem egyértelmű, megkérdezi a tulajdonost, mielőtt bármit változtatna.
4. Szabályonként, olvasással ellenőrzi a skillt: minden szabálynál megállapítja, hogy a skill megfelel-e, és eltérésnél fájl:sor hivatkozással idézi az eltérő szöveget. A linter nem helyettesíti ezt a lépést, mert a szabályok egy része (például a harmadik személyű `description`, a fő használati eset elöl, a hét kontextus-elv) mérlegelés, és nincs rá linter.
5. Lefuttatja a három lintert a skill mappáján, a SKILL.md Ellenőrzés szakasza szerint. A linter minden találata eltérés.
6. Saját skillnél eltérésenként csak azt változtatja meg, ami a szabály teljesítéséhez szükséges. Minden változtatás megnevezi a szabályt, amelyet követ. Ami egyik szabálytól sem tér el, az változatlan marad, akkor is, ha másképp is meg lehetne írni. Ha javított, a javított skill „Buktatók” szakaszába időtlen tanulság kerül, a SKILL.md 6. pontja szerint.
7. Változtatás után a három lintert újra lefuttatja, amíg tiszta nem lesz.
8. A jelentés szabályonként adja meg az eredményt: megfelel, vagy eltér (fájl:sor, idézet), és saját skillnél a változtatást a megnevezett szabállyal. Külső skillnél az eltérések javítás nélkül szerepelnek.

A mód nem futtat triggertesztet, vagyis nem méri, hogy a `description` betölti-e a skillt.
