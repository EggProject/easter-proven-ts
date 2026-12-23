# Források és ellenőrzés

## Tartalom

- [Hogyan készült az ellenőrzés](#hogyan-készült-az-ellenőrzés)
- [Állítás és forrás](#állítás-és-forrás)
- [Nem ellenőrzött](#nem-ellenőrzött)

## Hogyan készült az ellenőrzés

Minden állítás mögött a hivatalos docs.github.com oldal áll, és mellette legalább két független megerősítés a következőkből:

- **OpenAPI**: a GitHub gépi REST-leírása, `https://github.com/github/rest-api-description` (`api.github.com.2026-03-10.json` és `api.github.com.2022-11-28.json`).
- **Élő GET**: csak olvasó REST-hívás egy szervezeti tárolón, gh 2.107.0-val.
- **Introspekció**: GraphQL-séma lekérdezése (`__type`) élőben.
- **Changelog**: a GitHub Changelog bejegyzése.
- **gh súgó**: `gh issue --help`, `gh issue create|edit|view|list --help`, `gh project --help` (gh 2.107.0) és a gh manual.

Írási hívást (PATCH, POST, PUT, DELETE, mutáció) az ellenőrzés nem futtatott; az írási példák a hivatalos oldal, az OpenAPI és a GraphQL-séma alapján állnak.

## Állítás és forrás

| Állítás | Hivatalos oldal | Megerősítés |
|---|---|---|
| Natív státusz, értékek, kategóriák, jogosultság, automatikus váltások, projekt-szinkron | https://docs.github.com/en/issues/tracking-your-work-with-issues/learning-about-issues/about-issue-statuses | Changelog https://github.blog/changelog/2026-11-23-issue-statuses-and-repository-boards-are-in-public-preview/ ; élő GET (`status` mező, Draft kategóriája `backlog`) |
| PATCH/POST `status`, `duplicate_issue_id`, `type`, `issue_field_values`, `parent_issue_id` | https://docs.github.com/en/rest/issues/issues | OpenAPI (a PATCH törzs leírása szó szerint egyezik); changelog (státusz REST-en) |
| `GET planning-statuses`, 404 ha nem elérhető, fine-grained "Issues" read | https://docs.github.com/en/rest/repos/planning-statuses | OpenAPI (útvonal mindkét verzióban); élő GET |
| GraphQL `Issue.status`, `setIssueStatus`, `planningStatuses`, `category { key name }` | https://docs.github.com/en/graphql/reference/issues | introspekció; élő GraphQL-lekérdezés |
| Függőség végpontjai | https://docs.github.com/en/rest/issues/issue-dependencies | OpenAPI; élő GET (`blocked_by`, `blocking`) |
| Függőség gh-flagjei, `--json blockedBy,blocking` | https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/creating-issue-dependencies | gh súgó (`--add-blocked-by`); kiadási jegyzet https://github.com/cli/cli/releases/tag/v2.94.0 |
| Függőség korlátja (50), keresési minősítők (`is:blocked`) | nincs docs-oldal | Changelog https://github.blog/changelog/2025-08-21-dependencies-on-issues/ (egyetlen forrás) |
| Státusz keresési minősítők (`status:`, `category:`, `has:status`, `no:status`) | https://docs.github.com/en/search-github/searching-on-github/searching-issues-and-pull-requests | élő keresés (`gh api search/issues`, `gh issue list --search`); changelog 2026-11-23 (`status:` szűrő) |
| Sub-issue végpontjai, `sub_issue` egyes számú DELETE | https://docs.github.com/en/rest/issues/sub-issues | OpenAPI; élő GET (`sub_issues`, `parent` 404 szülő nélkül) |
| Sub-issue korlát (100, nyolc szint) | https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/adding-sub-issues | Changelog https://github.blog/changelog/2024-12-12-github-issues-projects-close-issue-as-a-duplicate-rest-api-for-sub-issues-and-more/ ; gh súgó (`--add-sub-issue`) |
| Relates to végpontjai | https://docs.github.com/en/rest/issues/issues (List issues related to an issue) | OpenAPI; élő GET; changelog https://github.blog/changelog/2026-09-25-personal-saved-views-for-repository-issues-and-more/ ; introspekció (`addRelatesTo`) |
| Issue suggestions végpontjai és szűrői | https://docs.github.com/en/rest/issues/issues (List issue suggestions) | OpenAPI; élő GET (üres lista); introspekció (`pendingSuggestions`) |
| Szervezeti issue típusok | https://docs.github.com/en/rest/orgs/issue-types | OpenAPI; élő GET; changelog https://github.blog/changelog/2025-03-18-github-issues-projects-rest-api-support-for-issue-types/ |
| Típuskorlát (25) | nincs docs-oldal | Changelog 2024-12-12 (fent); changelog https://github.blog/changelog/2026-11-11-issue-types-and-fields-are-available-for-personal-accounts/ |
| Szervezeti issue fields | https://docs.github.com/en/rest/orgs/issue-fields | OpenAPI; élő GET (Effort, Priority, Start date, Target date) |
| Mezőértékek: POST, PUT csere, üres tömb töröl, értékalakok | https://docs.github.com/en/rest/issues/issue-field-values | OpenAPI; changelog https://github.blog/changelog/2026-05-21-issue-fields-are-now-in-public-preview-for-all-organizations/ ; élő GET |
| Issue fields általános viselkedése, keresés, webhook-akciók | https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/adding-and-managing-issue-fields | Changelog https://github.blog/changelog/2026-07-02-issue-fields-are-now-generally-available/ ; introspekció (`setIssueFieldValue`) |
| Projects v2 REST elemek, mezők | https://docs.github.com/en/rest/projects/items , https://docs.github.com/en/rest/projects/fields | OpenAPI; élő GET (mezők, elemek); közösségi bejelentés https://github.com/orgs/community/discussions/172180 |
| Projects v2 GraphQL és scope-ok | https://docs.github.com/en/issues/planning-and-tracking-with-projects/automating-your-project/using-the-api-to-manage-projects | introspekció (`updateProjectV2ItemFieldValue` bemenete); gh súgó (`gh project`, `project` scope) |
| Fine-grained jogosultságok végpontonként | https://docs.github.com/en/rest/authentication/permissions-required-for-fine-grained-personal-access-tokens | a végpontok saját oldalai; OpenAPI |
| Webhook-események és akciók | https://docs.github.com/en/webhooks/webhook-events-and-payloads | https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/issue-status-webhooks-and-workflows ; changelog-bejegyzések (függőség, relates to: "webhooks") |
| API-verziók, alapértelmezés 2022-11-28, 2026-03-10 eltávolítja az `assignee`-t | https://docs.github.com/en/rest/about-the-rest-api/api-versions , https://docs.github.com/en/rest/about-the-rest-api/breaking-changes | Changelog https://github.blog/changelog/2026-03-12-rest-api-version-2026-03-10-is-now-available/ ; élő GET (`gh api --verbose`: `X-Github-Api-Version: 2022-11-28`; 2026-03-10 fejléccel nincs `assignee` kulcs) |
| gh natív flagek (típus, sub-issue, függőség) | https://docs.github.com/en/issues/tracking-your-work-with-issues/using-issues/adding-sub-issues | gh súgó 2.107.0; kiadási jegyzet https://github.com/cli/cli/releases/tag/v2.94.0 ; gh manual https://cli.github.com/manual/gh_issue_edit |
| `gh issue view --json` mezőlistájában nincs `status`, issue field, relates to | (gh saját kimenete) | gh súgó: `gh issue view N --json` mezőlistája; gh manual https://cli.github.com/manual/gh_issue_view |

## Nem ellenőrzött

- A függőségkorlát (50) és a típuskorlát (25): csak changelog írja, docs-oldal nem.
- A sub-issue keresési minősítők (`has:sub-issue`, `no:parent-issue`) és a függőségiek (`is:blocked`, `blocked-by:`): csak changelog írja.
- Az írási végpontok élő viselkedése (csak olvasó ellenőrzés futott).
- Hogy a `-f` (string) `issue_id` vagy `sub_issue_id` hibát ad-e; a skill ezért `-F`-et ír elő.
- Szervezeti issue field darabszám-korlát (a 25-ös korlátot csak a személyes fiókokról szóló changelog említi).
