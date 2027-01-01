// The function of map gives the walked list.
interface Basket {
  readonly prices: unknown[];
}
export function run(): void {
  const baskets: Basket[] = [];
  baskets.push({ prices: baskets });
  const lists = baskets.map((basket: Basket): unknown[] => basket.prices);
  for (const basket of baskets) {
    lists[0]?.push(basket);
  }
}
