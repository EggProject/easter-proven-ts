// The new prototype of the list has an operation of its own.
export function run(prices: number[]): number {
  Object.setPrototypeOf(prices, { pop(): undefined { return undefined; } });
  while (prices.length > 0) {
    prices.pop();
  }
  return 1;
}
