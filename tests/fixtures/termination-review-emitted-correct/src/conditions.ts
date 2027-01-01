import type { NonEmptyString, PositiveOrZeroInteger, PositiveInteger } from "@easter-proven-ts/types";
interface Item { readonly a: number }
function wantText(text: NonEmptyString): number { return text.length; }
export function either(first: string, second: string): number { const chosen = first ? first : second; return chosen ? wantText(chosen) : 0; }
export function counted(text: string): PositiveOrZeroInteger { let count: PositiveOrZeroInteger = 0; let rest = text; for (; rest;) { rest = rest.slice(1); count = 1; } return count; }
export function object(item?: Item): PositiveInteger { if (item) { return 1; } return 2; }
export default { counted, either };
