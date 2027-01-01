// Object.defineProperty puts the walked list into the field.
interface Basket {
  prices: string[];
}
export function run(): void {
  const list: string[] = ["a"];
  const basket: Basket = { prices: [] };
  Object.defineProperty(basket, "prices", { value: list });
  for (const entry of list) {
    basket.prices.push(entry);
  }
}
