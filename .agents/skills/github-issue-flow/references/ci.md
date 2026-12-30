# CI: draft PR-re ne induljon job

## Tartalom

- [A szabály](#a-szabály)
- [A beállítás](#a-beállítás)
- [Mit ellenőriz a verify](#mit-ellenőriz-a-verify)
- [Ha a verify hibát jelez](#ha-a-verify-hibát-jelez)

## A szabály

Ebben a folyamatban minden munka egy draft PR-rel indul, gyakran egy üres committal. A CI (GitHub Actions) ezért úgy van beállítva, hogy draft PR-re egyetlen job se fusson: a draft nem visz CI-percet, és a teljes ellenőrzés akkor indul, amikor a PR reviewra kész lesz. That happens only after the one review of the draft has run and every finding is closed, so no repair of a finding starts the CI.

## A beállítás

```yaml
on:
  pull_request:
    types: [opened, synchronize, reopened, ready_for_review]
  workflow_dispatch:

concurrency:
  group: ${{ github.event.pull_request.draft && format('ci-draft-{0}', github.run_id) || format('ci-{0}', github.event.pull_request.number || github.run_id) }}
  cancel-in-progress: true

jobs:
  test:
    if: github.event_name != 'pull_request' || !github.event.pull_request.draft
    runs-on: ubuntu-latest
```

1. **Minden job kihagyja a draftot** (`if:`). A kihagyott job nem indít runnert, ezért a draft akárhány pushra sem visz CI-percet. A `needs`-szel függő job is saját `if:`-et kap.
2. **A `ready_for_review` indítja a futást.** A `pull_request` alapból csak `opened`, `synchronize` és `reopened` eseményre fut, ezért a `types` listában szerepelnie kell. Utána a reviewra kész PR minden pushja futtatja a CI-t.
3. **Az újabb push törli ugyanannak a PR-nek a régebbi futását** (`ci-<szám>` csoport, `cancel-in-progress: true`).
4. **A draft futás saját csoportot kap** (`ci-draft-<run_id>`). Egy push és a „Ready for review” versenyezhet: a push futása még `draft: true`-t lát, és közös csoportban törölné a kész PR futását, így a fej ellenőrizetlen maradna.
5. **A skipped job proves nothing.** It reports the status "Success" and does not stop a merge, not even as a required check. While the pull request is a draft, GitHub refuses the merge. After "Ready for review" the CI normally runs again, but sometimes no run comes that is not skipped, and then the head has only skipped checks that look green. So before a merge, every workflow that skips a draft needs a run for the pull request on the final head that was neither skipped nor cancelled. When none has come a minute after "Ready for review", `gh pr ready <n> --undo` and then `gh pr ready <n>` ask for it again.

## Mit ellenőriz a verify

A `verify` az alapértelmezett branch `.github/workflows` mappájának minden `.yml` és `.yaml` fájlját kiolvassa. Abban a workflow-ban, amely `pull_request` vagy `pull_request_target` eseményre indul, hibát jelez, ha:

- a `types` listából hiányzik a `ready_for_review` (vagy nincs `types`, és így csak az alapesemények indítják);
- egy jobnak nincs olyan `if:` feltétele, amely a draftot nézi (a feltételben szerepel a `draft` szó);
- egy `cancel-in-progress: true` concurrency-csoport nem választja külön a draft futást (a csoportban nem szerepel a `draft` szó).

A `verify` egy egyszerű sorolvasóval nézi a fájlt, nem teljes YAML-értelmezővel: a legfelső szintű kulcsokat és az alattuk lévő egy szintet olvassa. Ha a `jobs` blokkot nem tudja kiolvasni, vagy a fájl 1 MB-nál nagyobb, kézi ellenőrzést kér. Ha nincs workflow-fájl, ezt külön `ok:` sorban írja ki.

## Ha a verify hibát jelez

Az ágens a hibát a usernek jelzi, közérthetően: melyik fájlban, melyik jobnál mi hiányzik, és mi történik miatta (a draft PR is CI-percet visz, vagy a kész PR futása törlődhet). Utána felajánlja a javítást: megmutatja a fenti beállítás hiányzó részeit az adott fájlra szabva. A workflow-fájlt csak a user beleegyezésével írja át, a repó saját PR-szabályai szerint, mert egy rossz átírás a teljes CI-t eltörheti.

Források: https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#pull_request („By default, a workflow only runs when a `pull_request` event's activity type is `opened`, `synchronize`, or `reopened`.”), https://docs.github.com/en/actions/writing-workflows/choosing-when-your-workflow-runs/using-conditions-to-control-job-execution („A job that is skipped will report its status as "Success".”, „It will not prevent a pull request from merging, even if it is a required check.”), https://docs.github.com/en/actions/writing-workflows/choosing-what-your-workflow-does/control-the-concurrency-of-workflows-and-jobs.
