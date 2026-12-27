// A getter for an object of this file, and a joined name on a value of the type any.
const settings: { readonly price: number } = { price: 1 };

Object.defineProperty(settings, "price", { get: (): number => 2 });

const open: any = { price: 1 };

open["pri" + "ce"] = 2;

export function priceOfSettings(): number {
  return settings.price;
}

export function isOpen(): boolean {
  return open.price === 2;
}
