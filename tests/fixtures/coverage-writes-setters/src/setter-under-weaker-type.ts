import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Offer {
  private held: PositiveOrZeroNumber = 1;

  get price(): number {
    return this.held;
  }

  set price(next: PositiveOrZeroNumber) {
    this.held = next;
  }
}

function lower(product: { price: number }): void {
  product.price = -1;
}

export function lowered(): number {
  const offer = new Offer();
  lower(offer);

  return offer.price;
}
function read(product: { readonly price: number }): number {
  return product.price;
}

export function counterpart(): number {
  const offer = new Offer();

  return read(offer);
}
