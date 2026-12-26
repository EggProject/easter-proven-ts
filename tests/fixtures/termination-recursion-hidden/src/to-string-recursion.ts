import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Item { toString(): string { return `${this}`; } }
export function f(): PositiveOrZeroNumber { const text = `${new Item()}`; return 1; }
