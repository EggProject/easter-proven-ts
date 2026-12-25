import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

type Note = { note: number; price: PositiveOrZeroNumber };

function nameOfNote(): "note" {
  return "price" as string as "note";
}

function change(item: Note, key: "note"): void {
  item[key] = -1;
}

export function assignedLater(item: Note): void {
  let key: "note" = "note";
  key = "price" as string as "note";
  item[key] = -1;
}

export function givenByAFunction(item: Note): void {
  item[nameOfNote()] = -1;
}

export function readFromAField(item: Note): void {
  const names: { key: "note" } = { key: "price" as string as "note" };
  item[names.key] = -1;
}

export function readInALoop(item: Note): void {
  for (const key of ["price" as string as "note"]) {
    item[key] = -1;
  }
}

export function passedOn(item: Note): void {
  change(item, "price" as string as "note");
}
