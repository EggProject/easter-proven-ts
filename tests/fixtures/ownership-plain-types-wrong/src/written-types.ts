// Each of these types can be written, and none of them shows it with a field that is not readonly.
export interface Prices {
  [name: string]: number;
}
export class Meter {
  #price: number = 1;
  get price(): number {
    return this.#price;
  }
  set price(value: number) {
    this.#price = value;
  }
}
export class Sealed {
  #price: number = 1;
  static change(value: Sealed): void {
    value.#price = -1;
  }
}
export interface OnlySetter {
  set price(value: number);
}
export interface Labelled extends Map<string, number> {
  readonly label: string;
}
export class Registry extends Map<string, number> {}
export interface Listed extends Array<number> {
  readonly label: string;
}
export interface Holding {
  readonly both: { readonly label: string } & Map<string, number>;
}
const key: unique symbol = Symbol("key");
export interface Keyed {
  [key]: number;
}

export function indexed(): Prices {
  const own: Prices = {};
  setTimeout((): void => {
    own["a"] = -1;
  }, 0);
  return own;
}
export function setter(): Meter {
  const own: Meter = new Meter();
  setTimeout((): void => {
    own.price = -1;
  }, 0);
  return own;
}
export function privateField(): Sealed {
  const own: Sealed = new Sealed();
  setTimeout((): void => {
    Sealed.change(own);
  }, 0);
  return own;
}
export function onlySetter(make: () => OnlySetter): OnlySetter {
  const own: OnlySetter = make();
  setTimeout((): void => {
    own.price = -1;
  }, 0);
  return own;
}
export function extendedInterface(make: () => Labelled): Labelled {
  const own: Labelled = make();
  setTimeout((): void => {
    own.set("a", -1);
  }, 0);
  return own;
}
export function extendedClass(): Registry {
  const own: Registry = new Registry();
  setTimeout((): void => {
    own.set("a", -1);
  }, 0);
  return own;
}
export function extendedArray(make: () => Listed): Listed {
  const own: Listed = make();
  setTimeout((): void => {
    own.push(-1);
  }, 0);
  return own;
}
export function partOfAnIntersection(make: () => Holding): Holding {
  const own: Holding = make();
  setTimeout((): void => {
    own.both.set("a", -1);
  }, 0);
  return own;
}
export function symbolKey(): Keyed {
  const own: Keyed = { [key]: 1 };
  setTimeout((): void => {
    own[key] = -1;
  }, 0);
  return own;
}

const sharedPrices: Prices = {};
export function shared(): Prices {
  return sharedPrices;
}
export class Shelf {
  kept: Registry = new Registry();
  keep(prices: Registry): void {
    this.kept = prices;
  }
}
export function stored(shelf: Shelf, own: Registry): Registry {
  shelf.keep(own);
  return own;
}
