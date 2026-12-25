import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
interface Fixed { readonly price: PositiveOrZeroNumber; readonly name: string }
const cache = new Map<string, Item>(); const saved: Item[] = [];
declare function load(): Item[];
export function fill(): void { const items: Item[] = [{ price: 1, name: "a" }, { price: 2, name: "b" }]; for (const one of items) { cache.set(one.name, one); } }
