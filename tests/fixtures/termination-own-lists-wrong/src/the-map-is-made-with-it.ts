// The Map is made with it.
export function f(names: string[]): number {
  const groups = new Map<string, string[]>([["a", names]]);
  for (const name of names) {
    const found = groups.get("a") ?? [];
    found.push(name);
    groups.set("a", found);
  }
  return groups.size;
}
