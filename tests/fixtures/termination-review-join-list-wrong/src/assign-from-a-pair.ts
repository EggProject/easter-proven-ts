// The arguments of Object.assign stand in a pair, and the second one has a pop of its own.
export function run(prices: number[]): number {
  const pair: readonly [number[], { pop: () => undefined }] = [prices, { pop: (): undefined => undefined }];
  Object.assign(...pair);
  while (prices.length > 0) {
    prices.pop();
  }
  return 1;
}
