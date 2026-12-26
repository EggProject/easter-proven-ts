import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
function store(items: Map<string, Raw>, settings: Raw): number { return items.getOrInsertComputed("tea", (): Raw => ({ price: settings.price })).price; }
export function use(items: Map<string, Raw>, settings: Raw): void { store(items, settings); settings.price = 0; items.clear(); }
