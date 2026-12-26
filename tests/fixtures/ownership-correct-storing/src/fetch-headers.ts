import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
interface Fixed { readonly price: PositiveOrZeroNumber; readonly name: string }
export async function load(url: string, token: string): Promise<number> { const headers = new Headers(); headers.set("a", token); const answer = await fetch(url, { headers }); return answer.status; }
