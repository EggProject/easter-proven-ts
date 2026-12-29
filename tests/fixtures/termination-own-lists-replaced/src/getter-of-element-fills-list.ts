// Reading the first element puts one more element into the list, so the loop never ends.
export function run(prices: number[]): number {
  let sum = 0;
  Object.defineProperty(prices, 0, { get(): number { prices.push(1); return 1; } });
  for (let index = 0; index < prices.length; index++) { sum = sum + (prices[0] ?? 0); }
  return sum;
}
export function inList(prices: number[]): number {
  let sum = 0;
  Object.defineProperty(prices, 0, { get(): number { prices.push(1); return 1; } });
  for (const price of prices) { sum = sum + price + (prices[0] ?? 0); }
  return sum;
}
