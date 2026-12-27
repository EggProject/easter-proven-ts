import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
const cache = new Map<string, Promise<string>>();
async function read(url: string): Promise<string> { const answer = await fetch(url); return answer.text(); }
export function text(url: string): Promise<string> { const known = cache.get(url); if (known !== undefined) { return known; } const started = read(url); cache.set(url, started); return started; }
