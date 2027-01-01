// An error that gets members says nothing about the lists of a loop.
interface Basket {
  readonly prices: number[];
}
export function addAll(baskets: readonly Basket[], limit: number): void {
  for (const basket of baskets) {
    basket.prices.push(1);
  }
  if (baskets.length > limit) {
    throw Object.assign(new Error("too many baskets"), { limit });
  }
}
