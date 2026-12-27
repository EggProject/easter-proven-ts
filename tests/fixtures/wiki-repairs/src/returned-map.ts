const sharedPrices: ReadonlyMap<string, number> = new Map([["tea", 1]]);

export function allPrices(): Map<string, number> {
  return new Map(sharedPrices);
}
