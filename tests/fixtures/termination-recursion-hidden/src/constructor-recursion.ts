import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Item { readonly inner: Item = new Item(); }
export function f(): PositiveOrZeroNumber { new Item(); return 1; }
