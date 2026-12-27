// The loop counts up to the length of a list that it makes longer.
interface Basket {
  readonly prices: unknown[];
}
export function add(baskets: readonly Basket[]): void {
  for (let index = 0; index < baskets.length; index++) {
    baskets[index]?.prices.push(baskets[0]);
  }
}
export function run(): void {
  const baskets: Basket[] = [];
  baskets.push({ prices: baskets });
  add(baskets);
}
