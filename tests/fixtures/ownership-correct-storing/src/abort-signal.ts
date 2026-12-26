import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber { return -1; }
interface Item { price: PositiveOrZeroNumber; name: string }
const controllers = new Set<AbortController>();
export async function load(url: string): Promise<number> { const controller = new AbortController(); controllers.add(controller); const answer = await fetch(url, { signal: controller.signal }); controllers.delete(controller); return answer.status; }
