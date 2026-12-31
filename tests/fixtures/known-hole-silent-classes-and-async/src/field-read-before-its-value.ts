interface Shelf {
  price: number;
}
export const shelf: Shelf = { price: 0 };

export class Item {
  readonly kept: number = this.keep();
  readonly price: number = 1;
  keep(): number {
    shelf.price = this.price;
    return 1;
  }
}

export class Offer {
  readonly kept: number = this.keep();
  constructor(readonly price: number) {}
  keep(): number {
    shelf.price = this.price;
    return 1;
  }
}
