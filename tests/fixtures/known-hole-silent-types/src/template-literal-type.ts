export function label(name: `item-${string}`): string {
  return name.startsWith("item-") ? "item" : "impossible";
}
