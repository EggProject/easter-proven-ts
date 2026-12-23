# Webhookok és workflow-triggerek

## Tartalom

- [Események](#események)
- [Státuszváltás payloadja](#státuszváltás-payloadja)

## Események

| Esemény | Akciók | Megjegyzés |
|---|---|---|
| `issues` | többek közt `status_changed`, `typed`, `untyped`, `field_added`, `field_removed` | minden `issues` payload hordozza az `issue.status`-t |
| `issue_dependencies` | `blocked_by_added`, `blocked_by_removed`, `blocking_added`, `blocking_removed` | |
| `sub_issues` | `parent_issue_added`, `parent_issue_removed`, `sub_issue_added`, `sub_issue_removed` | |
| `issue_relates_to` | `relates_to_added`, `relates_to_removed` | tárolók közötti kapcsolatnál tárolónként külön kézbesítés, a másik issue adatai nélkül |
| `projects_v2_item` | `archived`, `converted`, `created`, `deleted`, `edited`, `reordered`, `restored` | csak szervezeti szinten; public preview |

GitHub App feliratkozáshoz: az issue-eseményekhez "Issues" repository permission (read), a `projects_v2_item`-hez "Projects" organization permission (read).

Workflow-trigger példa:

```yaml
on:
  issues:
    types: [status_changed, field_added, field_removed]
```

## Státuszváltás payloadja

- `status`: amire váltott; `changes.status.from`: ahonnan (vagy `null`).
- `changes.state.from` és `changes.state_reason.from` csak akkor van, ha a váltás lezárta, újranyitotta vagy a lezárás okát cserélte.
- Az `issue.status` a kézbesítés összeállításakor érvényes állapot, ezért eltérhet a `status`-tól; egy változás hatását a `status` és a `changes` mondja meg.
- `sender` az, akinek a művelete a váltást okozta, automatikus váltásnál is (például PR linkelése).
- A `status_changed` minden váltáskor megy, az automatikusaknál is.
- Egyeztetés `id` vagy `category` szerint, név szerint nem.
