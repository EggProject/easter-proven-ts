export function label(name: `item-${string}`): string {
  return name.startsWith("item-") ? "item" : "impossible";
}

export function counted(name: `${"tea" | "milk"}-${boolean}-${bigint}`): string {
  return name.length > 0 ? "counted" : "impossible";
}
