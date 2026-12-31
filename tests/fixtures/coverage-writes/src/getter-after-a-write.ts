import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Offer {
  expense: number = 1;
  pieces: number = 1;
  get charge(): number {
    return this.expense;
  }
}

export function changed(offer: Offer): PositiveOrZeroNumber {
  if (!(offer.charge >= 0 && offer.charge < 9)) {
    return 1;
  }
  offer.pieces = -1;
  return offer.charge;
}
export function changedWrong(offer: Offer): PositiveOrZeroNumber {
  if (!(offer.charge >= 0 && offer.charge < 9)) {
    return 1;
  }
  offer.expense = -1;
  return offer.charge;
}
