import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export interface Item { price: PositiveOrZeroNumber }
export interface Raw { price: number }
export function control(): PositiveOrZeroNumber { return -1; }
const saved: Raw[] = [];
function store(item: Raw): void { saved.push(item); }
function keep(items: Map<string, Raw>): void { items.forEach(store); }
export function use(items: Map<string, Raw>): void { keep(items); items.clear(); }
