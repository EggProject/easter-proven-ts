import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Money {
  get cents(): PositiveOrZeroNumber {
    return 1;
  }
}

interface Amount {
  cents: number;
}

export function addedWrong(all: Set<Money>, amount: Amount): void {
  all.add(amount);
}

export function setWrong(all: Map<string, Money>, amount: Amount): void {
  all.set("a", amount);
}

export function startedWrong(amounts: Amount[]): Set<Money> {
  return new Set<Money>(amounts);
}

export function changedLaterWrong(): Map<string, Money> {
  const amount = { cents: 1 };
  const all = new Map<string, Money>();
  all.set("a", amount);
  amount.cents = -1;
  return all;
}

export function changedNameWrong(): Money {
  const amount = { cents: 1 };
  let money: Money = amount;
  for (let index = 0; index < 2; index += 1) {
    money = amount;
  }
  amount.cents = -1;
  return money;
}

export function missingWrong(all: Map<string, Money>): Money {
  return all.get("a")!;
}

export function takenWrong(all: Set<Money>, amount: Amount): void {
  const add = all.add;
  add.call(all, amount);
}

export function sharedWrong(all: Set<Money>, amount: Amount): void {
  Set.prototype.add.call(all, amount);
}
