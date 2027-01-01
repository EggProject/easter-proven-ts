export function readLater(prices: Record<string, number>): () => number {
  const tea = prices["tea"];
  return (): number => tea;
}
export function untypedLater(raw: any): () => number {
  let price = 1;
  price = raw;
  return (): number => price;
}
export function checkedLater(prices: Record<string, number>): () => number {
  const tea = prices["tea"] ?? 1;
  return (): number => tea;
}
