import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
export interface Box { price: number }
interface View { readonly price: number }
function view(box: Box): View { return box; }
export function use(): PositiveOrZeroNumber {
  const all = new Map<string, Box>([["a", { price: 5 }]]);
  const box = all.get("a");
  if (box === undefined) { return 0; }
  const seen = view(box);
  if (seen.price !== 5) { return 0; }
  box.price = 0;
  return seen.price - 5;
}
