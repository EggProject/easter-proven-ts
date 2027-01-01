import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

const lowestPrice = Math.ceil(9.5);

// Every price is at least lowestPrice, which is 10, so the first price is
// not negative. The prover does not analyse the call behind this constant:
// the counterexample it finds needs a negative lowestPrice, which the
// obligation mentions only through the hypothesis of every. That is
// CP200 listing lowestPrice, never CP100.

export function firstPrice(prices: readonly number[]): PositiveOrZeroNumber {
  if (prices.length > 0 && prices.every((price: number): boolean => Number.isFinite(price) && price >= lowestPrice)) {
    return prices[0];
  }
  return 0;
}

// Math.cos(0) is 1, and its text is "1". The prover knows the text only by a
// condition that mentions the result of Math.cos, which it does not analyse.

export function textOfCosine(): PositiveOrZeroNumber {
  const text = `${Math.cos(0)}`;
  return text === "0" ? -1 : 1;
}

export function addedTextOfCosine(): PositiveOrZeroNumber {
  const text = "" + Math.cos(0);
  return text === "0" ? -1 : 1;
}

// The loop never runs, because its condition needs a cosine above 5. The
// counterexample of an unrolled iteration relies on such a cosine.

export function neverLowered(): PositiveOrZeroNumber {
  let price = 1;
  let index = 0;
  while (Math.cos(0) > 5 && index < 2) {
    price = -1;
    index += 1;
  }
  return price;
}
