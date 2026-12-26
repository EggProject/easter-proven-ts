import type { PositiveOrZeroNumber, PositiveNumber } from "@easter-proven-ts/types";

// Another order of the parts of this formula once gave another answer.
declare function odd(): boolean;
export function largest(start: PositiveOrZeroNumber, step: number, choice: number, item: { price?: number }, list: readonly number[], limit: PositiveNumber, change: () => void): PositiveOrZeroNumber {
  let first: number = start; let second: number = 0; let third: number = 1; let flag: boolean = false; let known: number | undefined = item.price;
  if (odd()) { { const former: number = third; third = Math.abs(second); if (flag) { third = former; } } }
  if (known === undefined) { switch (choice) { case 1: const positive = (given: number): number => { let copy: number = given; return given > 0 ? given : 0; }; third = positive(second); flag = !flag; break; case 2: third = -1; default: if (choice === 2) { flag = !flag; second = -first; } if (limit > 2) { third = start; first = -second; } else { flag = true; second = start; flag = step > 2; } for (const element of list) { if (element > 1) { third = Math.max(second, element); } third = 2; change(); } } }
  if (step > 0) { first = third - 1; }
  if (step > 1) { first = third - 1; }
  flag = !flag;
  if (step > 5) { third = third - 1; }
  if (known === undefined) { third = Math.max(second, step - 0); if (first > first) { if (known === undefined) { known = undefined; } else { second = Math.max(second, step - 3); } third = Math.max(first, step - 3); } } else { try { const positiveAgain = (given: number): number => { let copyAgain: number = given; return given > 0 ? given : 0; }; first = positiveAgain(first); third = step; if (choice === 2) { known = (step > -2 ? first : second); first = (third > second ? first : second); } change(); } catch { flag = true; } finally { first = -third; } flag = false; first = Math.max(first, second); }
  if (known === undefined) { for (const element of list) { if (element > 2) { first = Math.max(second, element); } second = step; } for (let round = 0; round < 3; round++) { switch (choice) { case 1: flag = step > 2; first = -second; flag = false; break; case 2: third = Math.round(first); default: known = Math.max(third, step - 0); } switch (choice) { case 1: first = start; break; case 2: third = Math.max(third, 1); default: change(); } switch (choice) { case 1: third = start; break; case 2: first = 0; default: flag = false; } } }
  flag = true;
  if (step > 4) { third = third + 1; }
  if (step > 3) { first = second - 1; }
  if (step > 2) { third = third - 1; }
  return Math.max(first, 0);
}
