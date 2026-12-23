import type { NonEmptyString, PositiveOrZeroNumber, PositiveInteger } from "@easter-proven-ts/types";

// Objects the prover does not analyse: each obligation is CP200, never a
// silent pass.

type Item = { readonly sku: NonEmptyString; readonly price: PositiveOrZeroNumber; readonly quantity: PositiveInteger };

type Prices = { readonly [sku: string]: PositiveOrZeroNumber };

export class Wallet {
  balance: PositiveOrZeroNumber = 0;
  spend(amount: PositiveOrZeroNumber): PositiveOrZeroNumber {
    return this.balance - amount;
  }
}

// A cast does not check the value: the fields of a parsed object are not known.
export function parsed(text: string): Item {
  return JSON.parse(text) as Item;
}

// An index signature is not a field.
export function priceOf(prices: Prices, sku: string): PositiveOrZeroNumber {
  return prices[sku] ?? 0;
}
