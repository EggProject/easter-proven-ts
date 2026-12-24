import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function disposed(): PositiveOrZeroNumber {
  const stack = new DisposableStack();
  stack.defer((): void => {});
  stack.adopt(1, (): void => {});
  stack.use(null);
  stack.move().dispose();
  return stack.disposed ? 1 : -1;
}
export async function disposedLater(): Promise<PositiveOrZeroNumber> {
  const stack = new AsyncDisposableStack();
  stack.defer((): void => {});
  stack.adopt(1, (): void => {});
  stack.use(null);
  await stack.move().disposeAsync();
  return stack.disposed ? 1 : -1;
}
export function suppressed(): PositiveOrZeroNumber {
  return new SuppressedError(1, 2).error as number;
}
