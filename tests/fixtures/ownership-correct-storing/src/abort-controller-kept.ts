import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
export async function load(url: string): Promise<number> { const controller = new AbortController(); const timer = setTimeout((): void => { controller.abort(); }, 1000); const answer = await fetch(url, { signal: controller.signal }); clearTimeout(timer); return answer.status; }
