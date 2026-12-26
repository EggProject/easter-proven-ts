import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
interface Fixed { readonly price: PositiveOrZeroNumber; readonly name: string }
const elements = new Map<string, HTMLElement>();
export function show(name: string): void { const node = document.createElement("div"); elements.set(name, node); node.textContent = name; document.body.append(node); }
