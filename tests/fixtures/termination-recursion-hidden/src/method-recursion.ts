import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Item { total(): PositiveOrZeroNumber { return this.total(); } }
export function f(): PositiveOrZeroNumber { return new Item().total(); }
