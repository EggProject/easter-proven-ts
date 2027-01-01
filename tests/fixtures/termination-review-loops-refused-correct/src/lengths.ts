import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface OrderEverydayCorrect { readonly lines: readonly number[]; readonly tags?: readonly string[] }
export function aEverydayCorrect(groups: Record<string, readonly number[]>, key: string): number {
  const lines: readonly number[] = groups[key] ?? []; let lastEverydayCorrect: number = 0;
  for (let index: number = 0; index < lines.length; index += 1) { lastEverydayCorrect = index; }
  return lastEverydayCorrect;
}
export function bEverydayCorrect(groups: Map<string, readonly number[]>, key: string): number {
  const lines: readonly number[] | undefined = groups.get(key); let lastEverydayCorrect: number = 0;
  if (lines === undefined) { return 0; }
  for (let index: number = 0; index < lines.length; index += 1) { lastEverydayCorrect = index; }
  return lastEverydayCorrect;
}
export function dEverydayCorrect(order: OrderEverydayCorrect): number {
  const tags: readonly string[] = order.tags ?? []; let lastEverydayCorrect: number = 0;
  for (let index: number = 0; index < tags.length; index += 1) { lastEverydayCorrect = index; }
  return lastEverydayCorrect;
}
export function eEverydayCorrect(orders: readonly OrderEverydayCorrect[]): void {
  for (let at: number = 0; at < orders.length; at += 1) {
    const order: OrderEverydayCorrect = orders[at]!;
    for (let index: number = 0; index < order.lines.length; index += 1) { const seen: number = index; }
  }
}

export function fGroupOrEmptyCorrect(groups: Readonly<Record<string, readonly number[]>>, key: string): PositiveOrZeroNumber { const items = groups[key] ?? []; return items.length; }
