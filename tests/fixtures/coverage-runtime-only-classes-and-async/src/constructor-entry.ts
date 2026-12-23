import type { NonNegative } from "@easter-proven-ts/types";

export class Item {
  constructor(readonly price: NonNegative) {}
}
