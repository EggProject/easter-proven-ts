import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
interface Fixed { readonly price: PositiveOrZeroNumber; readonly name: string }
export async function load(url: string): Promise<number> { const controller = new AbortController(); const answer = await fetch(url, { signal: controller.signal }); if (answer.status > 400) { controller.abort(); } return answer.status; }
