// A field of a parameter that gets the group.
export function f(order: { names: string[] }): number {
  const groups = new Map<string, string[]>();
  const found = groups.get("a") ?? ["a"];
  order.names = found;
  for (const name of order.names) {
    found.push(name);
  }
  return groups.size;
}
