import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
interface Amount {
  amount: number;
}
export interface Order {
  amount: PositiveOrZeroNumber;
  pieces: number;
}
const amounts: Amount[] = [];
function lower(): void {
  for (const one of amounts) {
    one.amount = -1;
  }
}
export function watched(state: Amount & { pieces: number }): void {
  const seen = new Proxy(state, {
    get(target: Amount & { pieces: number }, key: string | symbol): unknown {
      amounts.push(target);
      return 1;
    },
  });
}
export function made(order: Order): PositiveOrZeroNumber {
  const pieces = order.pieces;
  lower();
  return order.amount;
}
