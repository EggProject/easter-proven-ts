---
name: clean
description: >-
  Az ágens a munkája végén eltakarítja a saját maradékait: leállítja a saját háttérfeladatait és monitorait, eltávolítja
  a worktree-ket, a helyi brancheket, az ideiglenes és scratchpad bejegyzéseket, a Docker konténereket, image-eket,
  volume-okat, hálózatokat és build cache-t, amelyeket ő vagy az általa indított ágensek hoztak létre. Egy csak olvasó szkript leltárt ad előtte és utána, a nem
  commitolt munka megmarad, és ami nem igazolhatóan saját, azt az ágens nem törli, hanem jelenti.
  Akkor töltődik be, ha egy munka, egy egység vagy egy munkamenet véget ér, és a jelentés előtt takarítani kell, vagy ha
  takarítást kérnek („takaríts fel”, „töröld a maradékot”, „töröld a régi worktree-ket”, „takarítsd ki, amit a korábbi
  munkamenetben csináltál”, „szabadítsd fel a Docker helyet”, „clean up after yourself”).
---
# Takarítás munka után

## Mikor használd

- Egy munka (issue, egység, review, mérés) végén, a jelentés előtt.
- Koordinátorként, amikor az általad indított ágensek futása véget ért: az ő maradékuk is a tiéd.
- Ha takarítást kérnek egy korábbi munkameneted maradékára, akár több napos maradékra is.
- Before a new run starts, when an earlier run of yours was interrupted: its remains go first, by the same procedure. What another process still uses stays.

Egy jellemző eset: egy issue párhuzamos egységei után sok worktree marad a worktree mappában, egy részükben nem commitolt változással, és a brancheik helyben megvannak. A temp mappában több projekt és munkamenet bejegyzései állnak, sok közülük régi. A Dockerben sok nagy dangling image és soha el nem indult (Created) konténer áll. Két worktree-ben még fut egy koordinátor és több háttérágens. A skill szerint a két futó worktree érintetlen marad, a tiszta saját worktree-k és a beolvadt saját branchek eltűnnek, a változást tartalmazó worktree-k blokkolóként maradnak egy kérdéssel, hogyan őrződjön meg a munka, a temp mappa és a Docker nem igazolható tételei pedig számmal és korral a jelentésbe kerülnek, törlés nélkül.

## Alapszabályok

1. **Csak a saját maradékodhoz nyúlsz.** Saját az, amit ez a munkamenet, egy korábbi munkameneted vagy egy általad indított ágens hozott létre, és ezt rekord igazolja: a létrehozó parancs kimenete (a `mktemp -d` kiírt útvonala, a `git worktree add` útvonala és branche, a `docker build` vagy `docker run` azonosítója, a háttérfeladat azonosítója), a munkamenet transcriptje vagy az ágens jelentése. A rekordot a leltár szkriptje keresi meg a munkamenet naplójában és a subagentjeiében (`own=yes`, a `record:` sor a létrehozó hívás), ezért csak arra kell emlékezned, amit a szkript nem ismer fel (Buktatók, `own=no`). A név, a kor és a hasonlóság nem igazolás.
2. **Ami nem igazolhatóan saját, az marad, hacsak a tulajdonos egy közös kérdésben jóvá nem hagyja.** A nem igazolt, de nem használt jelöltekről egyetlen kérdés szól, számozott listával (útvonal vagy azonosító, kor); amit a tulajdonos kiválaszt, az törölhető, a többit a jelentés megnevezi.
3. **Futó munkamenethez nem nyúlsz.** Egy worktree, könyvtár vagy konténer, amelyben más folyamata dolgozik, marad, akkor is, ha te hoztad létre.
4. **A nem commitolt munka nem vész el.** Nincs `--force`, `git branch -D`, `git stash`, `git reset`, `git checkout -- .` és `git clean`. A változást tartalmazó worktree és a be nem olvadt branch marad, blokkolóként jelented, és megkérdezed a tulajdonost, hogyan őrződjön meg a munka.
5. **Törlés csak pontos, teljes útvonallal vagy azonosítóval**, soha változóval vagy wildcarddal. Jó: `rm -rf <temp mappa>/mermaid-check.vUmHjK`. Rossz: `rm -rf $T/used-story-*`. A gép- vagy repository-szintű prune parancs (`docker image prune`, `docker container prune`, `docker system prune`, `git worktree prune`) nem használható, mert minden munkamenet egyező objektumát törli, nem csak a tiédet.
6. **Törlés előtt megnézed a célt:** a leltár sorát, és szükség szerint `ls -la <útvonal>` vagy `git --no-optional-locks -C <worktree> status`.

## Jóváhagyás

| Lépés | Jóváhagyás |
|---|---|
| Saját háttérfeladat vagy monitor leállítása az azonosítójával | nem kell |
| Futó szolgáltatás leállítása vagy újraindítása (dev szerver, futó konténer) | kell, lépésenként |
| Saját, tiszta worktree eltávolítása, saját, beolvadt branch törlése | nem kell |
| A munkamenet munkakönyvtárát tartalmazó könyvtár törlése (például a worktree, amelyben a munkamenet indult) | kell |
| Saját temp vagy scratchpad bejegyzés törlése pontos útvonallal | nem kell |
| Saját, nem futó konténer, saját image, volume, hálózat és builder törlése azonosítóval vagy pontos névvel | nem kell |
| Nem igazolható, de nem használt jelölt törlése | egyetlen közös kérdés, listával; csak a kiválasztott tétel törölhető |
| Más folyamata által használt, vagy biztosan nem saját maradék | nem törlöd: jelented, a tulajdonos dönt |
| Változást tartalmazó worktree, be nem olvadt branch | marad: kérdés, hogyan őrződjön meg |

## Eljárás

```mermaid
flowchart TD
    A["Leltár előtte: clean-inventory --session --json"] --> B["Saját lista: own=yes a naplóból"]
    B --> P["Egy közös kérdés a nem igazolt, nem használt jelöltekről"]
    P --> C["Saját háttérfeladatok és monitorok leállítása"]
    C --> D{"Tétel: own=yes, vagy a kérdésben jóváhagyva?"}
    D -->|nem| R["Marad, a jelentésbe kerül"]
    D -->|igen| E{"Más folyamata dolgozik benne (inUse)?"}
    E -->|"igen vagy unknown"| R
    E -->|nem| F{"Nem commitolt változás vagy be nem olvadt branch?"}
    F -->|igen| Q["Marad, blokkoló, kérdés a megőrzésről"]
    F -->|nem| G{"Jóváhagyás kell (táblázat)?"}
    G -->|igen| H["Kérdés a tulajdonosnak"]
    H -->|igen| I
    H -->|nem| R
    G -->|nem| I["Törlés pontos névvel: worktree, branch, temp, scratchpad, Docker"]
    I --> D
    R --> D
    Q --> D
    D -->|nincs több tétel| J["Leltár utána: clean-inventory --before"]
    J --> L{"Does your own record name a process that still runs (step 4)?"}
    L -->|yes| M["Stop it by its pid"]
    M --> L
    L -->|no| K(["Jelentés"])
```

1. **A mappák.** The task gives the paths of the worktree folder, the temp folder and the scratchpad folder; all three stand outside every repository. `git -C <checkout> worktree list --porcelain` shows where the existing worktrees stand. No tracked file, commit, issue, pull request or comment contains such a path: there a folder is named by its role. Create a temporary folder with the full template, `mktemp -d "<temp folder>/easter-proven-ts-XXXXXX"`, because without one `mktemp` ignores `TMPDIR` on macOS and makes the folder in the temporary folder of the system ([Apple's source](https://github.com/apple-oss-distributions/shell_cmds/blob/shell_cmds-329/mktemp/mktemp.c), confirmed by [an answer on Unix & Linux](https://unix.stackexchange.com/a/555214) and [a fix in the project hk](https://github.com/jdx/hk/pull/1984)), and start a command that makes temporary files itself (a test, the plugin) with `TMPDIR=<temp folder>`, which Node (`os.tmpdir()`) and Go (`os.TempDir()`) follow. A worktree mappában review- és futásmappák is állhatnak (például egy futás jelentésmappája): ami ezekben nem worktree, azt a leltár `--dir` kapcsolóval listázza. A projekt checkoutja az a repository, amelyből a worktree-k készültek. A Claude Code munkamenet saját scratchpadje (a rendszerprompt „Scratchpad directory” sora, `…/<munkamenet-azonosító>/scratchpad`) is egy `--dir`. So is the temporary folder of the system (`getconf DARWIN_USER_TEMP_DIR` on macOS, `/tmp` on Linux): a program that was started without `TMPDIR=<temp folder>` writes there. Most entries in it belong to other programs, and `inUse` sees only the working folders of processes, not their open files. So an entry there is yours only with a record, and one without a record is never offered in the common question of step 3.
2. **Leltár előtte**, egy saját, az 1. lépés sablonjával létrehozott könyvtárba, a skill mappájából futtatva ([scripts/clean-inventory.mjs](scripts/clean-inventory.mjs), csak olvas):

   ```bash
   node scripts/clean-inventory.mjs --repo <checkout> --dir <temp mappa> --dir <scratchpad> --dir <temporary folder of the system> --docker --session current --json > <saját temp könyvtár>/before.json
   node scripts/clean-inventory.mjs --repo <checkout> --dir <temp mappa> --dir <scratchpad> --dir <temporary folder of the system> --docker --session current > <saját temp könyvtár>/before.txt
   ```

   The temporary folder of the system can hold thousands of entries, so the readable output goes into a file too: read the lines you need from it, first those with `own=yes`.

   A `--session current` a Claude Code munkamenet naplóját olvassa (`$CLAUDE_CODE_SESSION_ID`, a fájl `~/.claude/projects/<projekt>/<azonosító>.jsonl`, a subagentekével együtt), és `own=yes` jelöli azt a tételt, amelyet egy sikeres, naplózott hívás hozott létre: a hívás a tétel útvonalát hozta létre (célként, nem forrásként), a tétel a hívás alatt született, a `mktemp` kiírta épp ezt az útvonalat, egy branch pedig ugyanabban a repositoryban készült. A munkamenet scratchpadjében (`…/claude-<uid>/<projekt>/<azonosító>/scratchpad`) minden tétel saját. Egy kódcella (REPL) shell parancsait a napló külön sorként, a kimenetükkel együtt őrzi, a szkript ezekből olvas. Ha a `CLAUDE_CONFIG_DIR` be van állítva, a napló az alatt van. Egy korábbi munkamenethez `--session <azonosító>` kell: az azonosítók a `ls -t ~/.claude/projects/<projekt>/*.jsonl` listában vannak, dátum szerint; ha a kérés nem nevezi meg egyértelműen a munkamenetet, a lehetséges munkamenetek is a közös kérdésbe kerülnek. Más harness naplójához `--transcript <fájl>`.

   Minden worktree-nél megadja a branchet, a változások számát (`changes`), a zárolást és azt, mely folyamatok dolgoznak benne (`inUse`: pid-ek, `no` vagy `unknown`), minden bejegyzésnél a kort napban (egy nem olvasható bejegyzésnél az `error` mezőt), a Dockerből az image-eket (a dangling image-eket `dangling=yes` jelöli) és a nem futó konténereket.
3. **Saját lista és egy közös kérdés.** Saját a leltár `own=yes` tétele (a `record:` sor megmondja, melyik hívás hozta létre), és amit a saját rekordod igazol (1. alapszabály). A többi jelöltről, amely a kérés körébe esik, `inUse=no`, és worktree-nél `changes=0` (például a temp mappa egy régi bejegyzése, amelyet a napló nem köt hozzád), egyetlen kérdést teszel fel, számozott listával: útvonal vagy azonosító, kor, és ahol a leltár megadja, méret. A válasz lehet „mind”, „egyik sem” vagy sorszámok; amit a tulajdonos kiválaszt, az a saját listára kerül. Minden leltársor vagy a saját listán van, vagy marad.
4. **Háttérfeladatok és monitorok.** A saját háttérfeladatokat és monitorokat a harness leállító eszközével, a feladat azonosítójával állítod le, egy saját folyamatot a rekordban szereplő pid-jével. Ez az első lépés, mert egy futó feladat újra létrehozhatja vagy fogva tarthatja a többit. Ami szolgáltatás (dev szerver, futó konténer), az a táblázat szerint kérdés.

   **Start a command so that nothing of it can stay behind.** Many time limits end only the process they were set on, and none does anything when the command ends before it. What the command put into the background then goes on without a parent and can use a processor for hours ([Node on ending a process](https://nodejs.org/api/child_process.html#subprocesskillsignal), confirmed by [an answer on Stack Overflow](https://stackoverflow.com/questions/28070796/node-js-killing-sub-processes-of-childprocess-spawn) and [the source of execa](https://app.unpkg.com/execa@10.2.0/files/lib/terminate/kill-descendants.js)).

   | The command | How it is started | What ends everything it started |
   |---|---|---|
   | is generated, or you do not know what it starts | in a container, as below | the end of the container, also for a process that left its group |
   | is known, and it or its children can go on in the background | `node scripts/run-group.mjs <seconds> <command> [arguments...]` ([scripts/run-group.mjs](scripts/run-group.mjs)) | the script ends the process group when the command ends, when the time is over (status 124) or when the script itself is ended |

   ```bash
   docker run --rm --init --network none --label easter-proven-ts=<issue number> --entrypoint timeout <image> -s KILL <seconds> sh -c "$(cat <own temporary folder>/command.sh)"
   ```

   The container ends with its first process, and the kernel then ends every process in it ([Linux manual, pid_namespaces](https://man7.org/linux/man-pages/man7/pid_namespaces.7.html), confirmed by [LWN](https://lwn.net/Articles/532748/) and [HackerNoon](https://hackernoon.com/the-curious-case-of-pid-namespaces-1ce86b6bc900)). The time limit stands inside the container, because the container goes on when only `docker run` is ended on the computer. `--init` is needed, because a first process that is `timeout` itself is not ended by the signal it sends. The command stands in a file of your own temporary folder: written between quotes into this line, a quote of its own would end the quotation, and the rest would run on the computer. A folder the command needs is given with `--mount`: give it only a temporary folder of your own.

   Two limits stay. A known command that leaves its group on purpose (`set -m`, `setsid`, `detached: true`) outlives `run-group.mjs`, and nothing forces an agent to use either way. So before the report look for what is left: `docker container ls --all --filter label=easter-proven-ts=<issue number>`, and `ps -axo pid,ppid,lstart,command`, where a process that was left behind has 1 as its parent. The inventory lists no processes. Stop one only by a pid that your own record names, after you compared its command and start time with the record once more, because the system gives a pid out again. Every other one stays, also with a similar command or time, because that proves nothing. The report names those that can come from your commands: hundreds of programs of the system have the parent 1 too.
5. **Worktree-k.** Saját worktree, ha `inUse=no` és `changes=0`: `git -C <checkout> worktree remove <pontos útvonal>`. The worktree of a merged pull request is removed only after the comparison of the heads in the skill `pull-requests` ("Merge"). Ha a git visszautasítja (változás, zárolás), a worktree marad, és blokkoló. A sikeres `git worktree remove` a worktree adminisztratív fájljait is törli, így utána nincs több takarítanivaló. A `git worktree prune` az 5. alapszabály alá esik.
6. **Branchek.** Saját branch, amelyet már egy worktree sem használ: `git -C <checkout> branch -d <branch>`. A branch of a merged pull request is checked and deleted in the order of the skill `pull-requests` ("Merge"), because after a squash merge `git branch -d` works only while the branch follows its own remote-tracking ref (`origin/<branch>`). Ha a git ezután is azt mondja, hogy nincs beolvadva, a branch marad, és blokkoló.
7. **Temp és scratchpad.** Egy `error` mezős bejegyzés marad, és a jelentésbe kerül. Saját bejegyzés, ha `inUse=no`: `rm -rf <pontos teljes útvonal>`. A létrehozója törli, ezért egy általad indított ágens bejegyzése akkor a tiéd, ha az ágens már nem fut.

   Two programs store things outside these folders, and the inventory does not show them. Start them so that they do not:

   | Program | How it is started | What it leaves behind otherwise |
   |---|---|---|
   | `claude -p` for a trial | with `--no-session-persistence` ([reference](https://code.claude.com/docs/en/cli-reference), confirmed by a run) | the folder `~/.claude/projects/<path of its working folder, with hyphens>`, also after that working folder is gone |
   | `go` of the computer | with `GOTOOLCHAIN=local`: when `go.mod` asks for a newer version, the command then fails and names it, and the newer `go` has to be on the `PATH` ([Go on toolchains](https://go.dev/doc/toolchain), confirmed by [the Tor Browser](https://gitlab.torproject.org/tpo/applications/tor-browser-build/-/issues/41345) and [GitLab](https://gitlab.com/gitlab-org/omnibus-gitlab/-/issues/8593)) | the newer toolchain in the module cache that all projects share (`go env GOMODCACHE`, there `golang.org/toolchain@…`) |

   A folder of `~/.claude/projects` is yours when it holds nothing but the sessions of your own trials; delete it by its exact path. `claude purge` also changes the settings of the computer, so it needs permission. A downloaded toolchain stays and goes into the report, because another project can use it by now. Never run `go clean -modcache`: it deletes the modules of every project.
8. **Docker.** Saját, nem futó konténer: `docker container rm --volumes <azonosító>`. Saját image: `docker image rm <azonosító>`, a konténerei után, mert egy konténer által használt image nem törölhető.

   The inventory does not list volumes, networks and build caches. Yours are those whose name or identifier a command of yours printed or was given; `docker volume inspect`, `docker network inspect` and `docker buildx inspect` show the target before it is deleted. Remove the anonymous volumes together with their container, the others after the containers that use them:

   | What | Command | What Docker does |
   |---|---|---|
   | anonymous volume, made by `docker run` or by the image, without a name | `docker container rm --volumes <identifier>`, together with its container | a volume with a name stays |
   | volume | `docker volume rm <name>` | refuses while a container uses it |
   | network | `docker network rm <identifier>` | refuses while a container is connected to it |
   | build cache | `docker buildx rm <name of your builder>`, without `--keep-state` | removes the builder and the volume with its cache |

   So that they can be found and removed, give each volume and network you create a label (`--label easter-proven-ts=<issue number>`), and build with a builder of your own: `docker buildx create --driver docker-container --name easter-proven-ts-<issue number>`, then `docker buildx build --builder easter-proven-ts-<issue number>`, with `--load` for an image that is to be run. The default builder cannot be removed, and you can clear its cache only with a prune command: what a build left there stays, and the report names it.

   Sources: Docker on [volumes](https://docs.docker.com/reference/cli/docker/volume/rm/), [networks](https://docs.docker.com/reference/cli/docker/network/rm/), [anonymous volumes](https://docs.docker.com/reference/cli/docker/container/rm/), [builders](https://docs.docker.com/build/builders/manage/) and [their cache](https://docs.docker.com/build/builders/drivers/docker-container/). Confirmed for volumes by [Linuxize](https://linuxize.com/post/how-to-remove-docker-images-containers-volumes-and-networks/) and [IONOS](https://www.ionos.com/en-ie/digitalguide/server/configuration/remove-a-docker-volume/), for networks by Linuxize and [Baeldung](https://www.baeldung.com/ops/docker-networking-network-has-active-endpoints-error), for anonymous volumes by IONOS and [KodeKloud](https://notes.kodekloud.com/docs/DevOps-Interview-Questions-and-Answers-Scenario-Based-Prep/Docker/Why-docker-rm-Doesnt-Free-All-Disk-Space/page), for builders by [the manual at Linux Command Library](https://linuxcommandlibrary.com/man/docker-buildx-rm) and [a measurement](https://dev.to/kalemi/clear-the-docker-build-cache-and-what-each-command-cannot-reach-10pi).
9. **Leltár utána**, az előző kimenettel összevetve:

   ```bash
   node scripts/clean-inventory.mjs --repo <checkout> --dir <temp mappa> --dir <scratchpad> --dir <temporary folder of the system> --docker --before <saját temp könyvtár>/before.json > <saját temp könyvtár>/after.txt
   ```

   A `gone since --before` lista pontosan a törölt saját tételeket tartalmazza. Ha más is eltűnt, azt nem te törölted: a jelentés megnevezi. The temporary folder of the system is the exception: other programs delete their entries there all the time, so the report does not name them. Végül a leltár saját temp könyvtárát is törlöd, pontos útvonallal.
10. **Jelentés:** mit töröltél, mi maradt blokkolóként (útvonal, a változások száma, a kérdés a megőrzésről), mi nem a tiéd vagy nem igazolható (darabszám, legrégebbi kor, összméret, ahol a leltár megadja), és mely lépések várnak jóváhagyásra.

## Buktatók

- **Rekord nélkül minden marad:** ha az ágens maga keresi a létrehozó parancsot, nem találja (egy korábbi munkamenet nincs a kontextusában, a kódcella változóval írja az útvonalat), ezért csak jelentést ír, és semmit nem töröl. Ezért a leltár szkriptje olvassa a munkamenet és a subagentjei naplóját (`--session`), és ami így sem igazolható, arról egyetlen közös kérdés dönt.
- **Egy útvonal említése nem rekord:** ha a napló bármely parancsa, amely az útvonalat és egy létrehozó szót tartalmaz, rekordnak számít, idegen tétel is sajátnak látszik: a `cp` forrása, egy `echo mkdir …` szövege, egy `||` után ki sem futó parancs, egy kódcella JavaScript-írása (a szövegéből nem látszik, lefutott-e), egy már meglévő mappára futó `mkdir -p`, egy elbukott `docker run --name`, egy másik repository azonos nevű branche, vagy egy másik folyamat mappája, amely csak a `mktemp` mintájára illik. Ezért a szkript csak a sikeres hívás célútvonalát, a hívás alatti születési időt, a `mktemp` kiírt útvonalát és a repository egyezését fogadja el, minden mást a közös kérdés dönt el.
- **`own=no` on an item you made:** the script reads only some forms of a command. It misses, for example, a folder whose path the call printed only inside a longer line. It also names on stderr each line of a transcript that is longer than the longest text of Node.js (about 512 MB) and was not read. So an inventory without `own=yes` proves the clean-up only together with your own records (basic rule 1): go through them too.
- **`inUse=unknown`:** az `lsof` nem futott, így nem tudni, dolgozik-e benne folyamat. Úgy kezeled, mint egy futó munkamenetet: a tétel marad.
- **A gépszintű prune szűrővel sem a létrehozót választja:** a `docker image prune` a gép minden dangling image-ét törli, és a `--filter` csak kor (`until`) vagy címke (`label`) szerint szűkít, így más munkamenet egyező image-ét is viszi. Ezért csak azonosítóval törölsz.
- **A `git status` írhat:** alapból frissíti és kiírja az indexet, és az ehhez vett `index.lock` egy másik munkamenet git parancsát megbuktathatja abban a worktree-ben. Ezért a leltár a `git --no-optional-locks status` alakot használja, és egy kézi ellenőrzés is így fut.
- **A `docker image ls` alapból elrejti a dangling image-eket, a `--all` pedig a köztes rétegeket is mutatja:** ezért a leltár a címkézett és a dangling image-eket külön listázza, és így a saját, címkézett image törlése is látszik az összevetésben.
- **A `--force` a biztonságot kapcsolja ki:** a `git worktree remove` épp azért utasítja vissza a változást tartalmazó worktree-t, hogy a munka ne vesszen el. A visszautasítás blokkoló, nem akadály, amelyet meg kell kerülni.
- **A munkakönyvtár a törlendő worktree-ben:** ha a munkamenet a saját worktree-jében fut, annak eltávolítása elveszi a munkakönyvtárát. Ez a táblázat szerint jóváhagyást kér, és a sor végére kerül.
- **A worktree removed before its branch is examined:** when the branch then turns out to hold unmerged commits, the place to continue them is gone. Compare the heads first (step 5).
- **Stopping by a name or a pattern:** `pkill` and `killall` choose a process by its text, not by who started it, so they end the processes of others too. On macOS every word behind the first pattern is one more pattern: `pkill -f <own script> 0` ends every process of the user that has a `0` in its command line, except itself and its own ancestors ([Apple's source](https://github.com/apple-oss-distributions/adv_cmds/blob/main/pkill/pkill.c), confirmed by the manuals of [NetBSD](https://man.netbsd.org/pkill.1) and [OpenBSD](https://man.openbsd.org/pgrep)). So neither of them is used, also not with an exact name, and no list of `pgrep` goes to `kill`: a process is stopped only with `kill <pid>`, where the pid stands in your own record and was compared as step 4 says.

## Ellenőrzés

- A 9. lépés `gone since --before` listája pontosan a saját listán törölt tételeket nevezi meg, és a megmaradt saját tételek mindegyikének oka van a jelentésben. Entries of other programs in the temporary folder of the system do not count here.
- The clean-up is proven by an empty list, not by the commands that deleted: the inventory of step 9, run with `--session current` as well, shows no `own=yes` item except the blockers of the report, and nothing that only your own records name is left (the pitfall `own=no`). It lists no Docker volumes, networks and builders, so these are looked up by the label or name they were created with, and nothing of yours is left there either: `docker volume ls --filter label=<label>`, `docker network ls --filter label=<label>`, and for each builder of yours `docker buildx inspect <name>`, which answers `no builder "<name>" found`. Never list the builders with `docker buildx ls`: it contacts every builder and context of the computer, remote ones too ([source of buildx](https://github.com/docker/buildx/blob/v0.37.2/commands/ls.go), [Docker's reference](https://docs.docker.com/reference/cli/docker/buildx/ls/), confirmed by [a report in the Docker forum](https://forums.docker.com/t/docker-continuously-making-unnecessary-ssh-connections-to-remote-servers/136132)).
- A szkript változtatása után a tesztjei a skill mappájából: `node --test scripts/test/` ([scripts/test/clean-inventory.test.mjs](scripts/test/clean-inventory.test.mjs), [scripts/test/run-group.test.mjs](scripts/test/run-group.test.mjs)).
- The script uses a variable, a `~` or the folder of a `cd` only behind shell text that is made of forms, builtins and options written down in it. Behind anything else they are unknown, and the entry stays in the list with `own=no`. The comments of the script state the rules. Something new goes in only when both shells read it the same way and it changes no variable and no folder that the script does not follow.
- The tests hold only the forms that somebody thought of, so two more runs, outside the repository, belong to such a change. First, a small program puts calls together at random, runs each in bash 3.2 and in zsh inside a container, with stand-ins for `mkdir` and `touch` that only print their arguments, and compares the paths with what the old and the new script believe: a path that the call did not make is a wrong `own=yes`, and none may be new. Second, both scripts read the same recorded calls, and each path that only the old one finds needs a reason: a common form that both shells read the same way is missing in the script.
