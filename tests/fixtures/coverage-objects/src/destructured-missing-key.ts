export function priceWrong(prices: Record<string, number>): number {
  const { tea } = prices;
  return tea;
}
export function firstWrong(prices: number[]): number {
  const [first] = prices;
  return first;
}
export function price(prices: Record<string, number>): number {
  const { tea = 1 } = prices;
  return tea;
}
