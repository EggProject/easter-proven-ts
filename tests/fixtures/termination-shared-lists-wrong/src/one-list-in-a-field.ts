// The field of the element is the list that the loop reads.
interface Basket {
  prices: unknown[];
}
export function add(baskets: Basket[]): void {
  for (const basket of baskets) {
    basket.prices.push(basket);
  }
}
export function run(): void {
  const basket: Basket = { prices: [] };
  const baskets: Basket[] = [basket];
  basket.prices = baskets;
  add(baskets);
}
