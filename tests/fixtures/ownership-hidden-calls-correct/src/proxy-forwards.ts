import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";
export function control(): PositiveOrZeroNumber {
  return -1;
}
class Counter {
  amount: number;
  steps: number = 0;
  constructor(amount: number) {
    this.amount = amount;
  }
}
function raise(counter: Counter): void {
  counter.amount += 1;
}
const changes: string[] = [];
function observed(counter: Counter): Counter {
  return new Proxy(counter, {
    get(target: Counter, key: string | symbol, receiver: unknown): unknown {
      changes.push(String(key));
      return Reflect.get(target, key, receiver);
    },
    set(target: Counter, key: string | symbol, value: unknown, receiver: unknown): boolean {
      changes.push(String(key));
      return Reflect.set(target, key, value, receiver);
    },
  });
}
export function watched(): number {
  const counter = observed(new Counter(1));
  counter.amount = 2;
  raise(counter);
  counter.steps = 3;
  return counter.amount + counter.steps;
}
export function plain(): number {
  const counter = new Counter(1);
  raise(counter);
  raise(counter);
  return counter.amount + counter.steps;
}
