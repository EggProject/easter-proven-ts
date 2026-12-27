// The caller gives an object with one list in both fields.
interface Basket {
  readonly prices: string[];
  readonly names: string[];
}
export function copy(basket: Basket): void {
  const { prices, names } = basket;
  for (const price of prices) {
    names.push(price);
  }
}
export function run(): void {
  const list: string[] = ["a"];
  copy({ prices: list, names: list });
}
