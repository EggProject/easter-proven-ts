// The functions compile: each caller has to prove that its value has no cycle.

import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Row { readonly behind: Row | undefined }
export function walkRow(first: Row): PositiveOrZeroNumber { let current: Row | undefined = first; while (current !== undefined) { current = current.behind; } return 1; }

class Loop { public behind: Loop | undefined = this; }
export function walkLoop(): PositiveOrZeroNumber {
  return walkRow(new Loop()); // CP200
}

interface Plant { readonly shoots: readonly Plant[] }
export function countPlant(plant: Plant): PositiveOrZeroNumber { let count = 1; for (const shoot of plant.shoots) { count = count + countPlant(shoot); } return 1; }

export function countRing(): PositiveOrZeroNumber {
  const shoots: Plant[] = [];
  const ring: Plant = { shoots };
  shoots.push(ring);
  return countPlant(ring); // CP200
}
