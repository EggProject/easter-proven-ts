import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export function changed(): PositiveOrZeroNumber {
  const cells = new Int32Array(new SharedArrayBuffer(8));
  Atomics.store(cells, 0, 1);
  Atomics.add(cells, 0, 1);
  Atomics.sub(cells, 0, 1);
  Atomics.and(cells, 0, 1);
  Atomics.or(cells, 0, 1);
  Atomics.xor(cells, 0, 0);
  Atomics.exchange(cells, 0, 1);
  return Atomics.compareExchange(cells, 0, 1, 1);
}
export function waited(): PositiveOrZeroNumber {
  const cells = new Int32Array(new SharedArrayBuffer(8));
  Atomics.pause();
  const outcome = Atomics.wait(cells, 0, 1);
  const pending = Atomics.waitAsync(cells, 0, 1);
  return outcome === "not-equal" && !pending.async && Atomics.isLockFree(4) ? Atomics.notify(cells, 0) : -1;
}
