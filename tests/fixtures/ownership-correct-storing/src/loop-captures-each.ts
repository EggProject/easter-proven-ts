import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
export function watch(items: Item[]): void { for (const item of items) { setTimeout((): void => { console.log(item.name); }, 10); } }
