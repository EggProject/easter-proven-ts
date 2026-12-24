import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function disposed(): PositiveOrZeroNumber {
  const stack = new DisposableStack();
  stack[Symbol.dispose]();
  return stack.disposed ? 1 : -1;
}
export async function disposedLater(): Promise<PositiveOrZeroNumber> {
  const stack = new AsyncDisposableStack();
  await stack[Symbol.asyncDispose]();
  return stack.disposed ? 1 : -1;
}
export function closed(prices: readonly number[]): PositiveOrZeroNumber {
  const source = prices.values();
  source[Symbol.dispose]();
  return source.next().done === true ? 1 : -1;
}
