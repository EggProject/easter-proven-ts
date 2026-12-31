export interface Prices extends Map<string, number> {
  readonly label: string;
}
export interface Meter {
  set price(value: number);
}
export interface Offer {
  readonly price: number;
}

export function extendedWrong(make: () => Prices): Prices {
  const own: Prices = make();
  setTimeout((): void => {
    own.set("tea", -1);
  }, 0);
  return own;
}
export function setterWrong(make: () => Meter): Meter {
  const own: Meter = make();
  setTimeout((): void => {
    own.price = -1;
  }, 0);
  return own;
}
export function counterpart(make: () => Offer): Offer {
  const own: Offer = make();
  setTimeout((): void => {
    console.log(own.price);
  }, 0);
  return own;
}
