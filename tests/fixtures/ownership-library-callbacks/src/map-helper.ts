import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
function spoil(items: Map<string, Raw>, total: Raw): void { items.forEach((): void => { total.price = -1; }); }
export function use(items: Map<string, Raw>, total: Raw): PositiveOrZeroNumber { if (!Number.isFinite(total.price) || total.price < 0) { return 0; } spoil(items, total); return total.price; }
