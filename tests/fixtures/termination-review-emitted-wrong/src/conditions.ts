import type { NonEmptyString, PositiveInteger } from "@easter-proven-ts/types";
interface Sized { readonly length: number }
interface Holder { item: Sized }
function wantText(text: NonEmptyString): number { return text.length; }
export function otherBranch(text: string): number { return text ? 0 : wantText(text); }
export function behind(text: string): number { if (text) { return 1; } return wantText(text); }
export function optional(text?: string): number { if (text) { return 0; } return wantText(text ?? ""); }
export function shorter(text: string): number { return text ? wantText(text.slice(1)) : 0; }
export function least(): PositiveInteger { const item: Sized = "" as Sized; if (item) { return 1; } return 0; }
export function plainly(): PositiveInteger { const item: Sized = ""; if (item) { return 1; } return 0; }
export function made(text: string): PositiveInteger { const item: Sized = text; if (item) { return 1; } return 0; }
export function parsed(text: string): PositiveInteger { const item: Sized = JSON.parse(text) as Sized; if (item) { return 1; } return 0; }
export function held(text: string): PositiveInteger { const box: Holder = { item: { length: 1 } }; box.item = text; if (box.item) { return 1; } return 0; }
export function negated(text: string): PositiveInteger { const item: Sized = JSON.parse(text) as Sized; if (!item) { return 0; } return 1; }
export function list(text: string): PositiveInteger { const items: Sized[] = [text]; for (const item of items) { if (item) { return 1; } return 0; } return 1; }
