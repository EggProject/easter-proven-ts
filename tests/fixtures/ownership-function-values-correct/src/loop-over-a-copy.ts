import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Plain {
  value: number;
}
const kept: Plain[] = [];
function store(item: Plain): void {
  kept.push(item);
}
export function storeAll(list: Plain[]): void {
  const copy = [...list];
  for (const item of copy) {
    store(item);
  }
}
