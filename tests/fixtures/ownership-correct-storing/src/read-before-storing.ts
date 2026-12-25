import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
export async function one(url: string): Promise<number> { const controller = new AbortController(); const signal = controller.signal; const answer = await fetch(url, { signal }); return answer.status; }
