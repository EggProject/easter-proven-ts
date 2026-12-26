import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
export async function one(url: string): Promise<number> { const headers = new Headers(); const answer = await fetch(url, { headers: new Headers(headers) }); return answer.status; }
export async function two(url: string, headers: Record<string, string>): Promise<number> { const answer = await fetch(url, { headers: { ...headers } }); return answer.status; }
