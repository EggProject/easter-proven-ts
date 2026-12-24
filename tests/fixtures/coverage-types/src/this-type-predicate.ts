import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

export class Account {
  readonly balance: number;
  constructor(balance: number) {
    this.balance = balance;
  }
  isOpen(): this is { readonly balance: PositiveOrZeroNumber } {
    return Number.isFinite(this.balance) && this.balance >= 0;
  }
}
export function balanceOf(account: Account): PositiveOrZeroNumber {
  return account.isOpen() ? account.balance : 0;
}
