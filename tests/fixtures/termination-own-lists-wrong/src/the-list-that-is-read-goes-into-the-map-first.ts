// The list that is read goes into the Map first.
export function f(names: string[]): number {
  const groups = new Map<string, string[]>();
  groups.set("a", names);
  for (const name of names) {
    const found = groups.get("a") ?? [];
    found.push(name);
    groups.set("a", found);
  }
  return groups.size;
}
