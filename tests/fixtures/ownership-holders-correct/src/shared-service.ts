import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
export interface Clock {
  now(): number;
}
export class Orders {
  constructor(private readonly clock: Clock) {}
  orderedAt(): number {
    return this.clock.now();
  }
}
export class Bills {
  constructor(private readonly clock: Clock) {}
  billedAt(): number {
    return this.clock.now();
  }
}
export function start(clock: Clock): number {
  const orders = new Orders(clock);
  const bills = new Bills(clock);
  return orders.orderedAt() + bills.billedAt();
}
