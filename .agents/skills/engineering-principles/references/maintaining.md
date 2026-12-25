# Maintaining this skill

Only for changing the principles themselves. The index in
[SKILL.md](../SKILL.md) and every file in `references/` except `review.md`
and this file are generated. The Hungarian principles
document is canonical: it is the visual plan whose id is the `source.plan`
value of [source/principles.hu.json](../source/principles.hu.json), a snapshot
of its confirmed rows. [source/principles.en.json](../source/principles.en.json)
holds the English text of each row with the hash of the Hungarian text it
translates.

1. Change the Hungarian document.
2. Refresh the snapshot: [scripts/sync-principles](../scripts/sync-principles)
   `--import`. It replaces the whole snapshot. A scope note that the document does
   not have, such as `lepes-research-scope`, is lost with it: compare the
   snapshot with Git, and put such a note back into both files of `source/`.
3. Rewrite the English entries it reports as stale, and mark each one current:
   `scripts/sync-principles --stamp <id>`.
4. Regenerate the index and the references: `scripts/sync-principles`.

## Pitfalls

- **Editing the generated part by hand:** the index and the files in
  `references/` (except `review.md` and this file) are built from the
  sources, so a hand edit is lost on the next run and `--check` fails. Change
  the principle in the Hungarian document; the steps above start there.
- **Stale English text:** after `--import`, the English entry of every
  changed Hungarian row is stale until you rewrite it and stamp it
  (`--stamp`).
