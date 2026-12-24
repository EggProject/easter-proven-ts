export function described(key: symbol): string {
  return typeof key === "symbol" ? "key" : "impossible";
}
