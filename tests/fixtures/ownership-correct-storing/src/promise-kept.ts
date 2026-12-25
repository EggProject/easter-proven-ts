import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
const pending = new Map<string, Promise<number>>();
async function fetchCount(name: string): Promise<number> { const answer = await fetch(name); return answer.status; }
export function count(name: string): Promise<number> { const known = pending.get(name); if (known !== undefined) { return known; } const started = fetchCount(name); pending.set(name, started); return started; }
