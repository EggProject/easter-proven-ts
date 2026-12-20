import type { Owned } from "@easter-proven-ts/types";

type Person = { name: string };

// A copy has its own holder.

export function copiesNames(names: readonly string[]): string[] {
  return [...names];
}

// A readonly array cannot be changed, so it may have two holders.

export function readonlyNames(names: readonly string[]): readonly string[] {
  return names;
}

// A string is copied: it has no holder.

export function namedPerson(name: string): Person {
  return { name };
}

// An Owned parameter may be changed and returned.

export function addedName(names: Owned<string[]>, name: string): string[] {
  names.push(name);
  return names;
}
