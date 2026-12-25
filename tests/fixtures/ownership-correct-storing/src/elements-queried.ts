import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
interface Fixed { readonly price: PositiveOrZeroNumber; readonly name: string }
const shown = new Map<string, Element>();
export function mark(root: HTMLElement): void { for (const child of root.querySelectorAll("a")) { shown.set(child.id, child); } }
