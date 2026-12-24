import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

// The test checks a copy of this file that holds the bytes a marker in double
// braces names. No file of the repository holds bytes that are not valid UTF-8.
interface Offer {
  readonly "price{{ED A0 80}}"?: PositiveOrZeroNumber;
}

export function isOffer(offer: Offer): boolean {
  return offer !== undefined;
}
