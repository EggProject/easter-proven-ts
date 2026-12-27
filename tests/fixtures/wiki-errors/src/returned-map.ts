const sharedPrices: ReadonlyMap<string, number> = new Map([["tea", 1]]);

export function allPrices(): ReadonlyMap<string, number> {
  return sharedPrices;
}
