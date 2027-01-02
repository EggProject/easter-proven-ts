import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

interface Box {
  total: number;
}
interface Holder {
  inner: Box[];
}
interface Pair {
  inner: Box;
}
function spoil(holder: Holder): void {
  for (const box of holder.inner) {
    box.total = -1;
  }
}
function spoilPair(holder: { pair: Pair }): void {
  holder.pair.inner.total = -1;
}
function readPair(holder: { pair: Pair }): PositiveOrZeroNumber {
  return 1;
}
export function elementWrong(holder: Holder): PositiveOrZeroNumber {
  const inner = holder.inner;
  const made: Box = { total: 0 };
  inner[0] = made;
  spoil(holder);
  return made.total;
}
export function fieldWrong(holder: { pair: Pair }): PositiveOrZeroNumber {
  const pair = holder.pair;
  const made: Box = { total: 0 };
  pair.inner = made;
  spoilPair(holder);
  return made.total;
}
export function notStored(holder: { pair: Pair }): PositiveOrZeroNumber {
  const made: Box = { total: 0 };
  spoilPair(holder);
  return made.total;
}
