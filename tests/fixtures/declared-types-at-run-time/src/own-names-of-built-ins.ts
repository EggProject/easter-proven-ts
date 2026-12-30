import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// The checks use the built-in objects, although the module has classes with their names.
export class Map {}
export class Array {}
export class Reflect {}
export class RangeError {}

export interface Folder {
  readonly size: PositiveOrZeroNumber;
  readonly folders: readonly Folder[];
}

export function countOf(folder: Folder, changed: Date): number {
  return folder.folders.length + changed.getTime();
}

// The name in the block hides nothing from the checks.
{
  const globalThis = { currency: "EUR" };
  if (globalThis.currency === "") {
    throw new Error("no currency");
  }
}
