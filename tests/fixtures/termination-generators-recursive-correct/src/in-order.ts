import type { PositiveOrZeroInteger } from "@easter-proven-ts/types";

// The generators start themselves again before they have given an element, and the recursion ends.
interface Branch { readonly value: number; readonly left?: Branch; readonly right?: Branch }
export function* inOrder(branch: Branch): Generator<number> { if (branch.left !== undefined) { yield* inOrder(branch.left); } yield branch.value; if (branch.right !== undefined) { yield* inOrder(branch.right); } }
export function* upTo(left: PositiveOrZeroInteger): Generator<number> { if (left > 0) { yield* upTo(left - 1); } yield left; }
export function sumOf(branch: Branch): number { let sum = 0; for (const value of inOrder(branch)) { sum += value; } return sum; }
export function sumTo(left: PositiveOrZeroInteger): number { let sum = 0; for (const value of upTo(left)) { sum += value; } return sum; }
export function ownBranch(): number { return sumOf({ value: 1, left: { value: 2 }, right: { value: 3 } }); }
