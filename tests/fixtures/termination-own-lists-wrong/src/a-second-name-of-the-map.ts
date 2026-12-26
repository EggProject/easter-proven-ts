// A second name of the Map.
export function f(names: string[]): number {
  const groups = new Map<string, string[]>();
  const second = groups;
  second.set("a", names);
  for (const name of names) {
    const found = groups.get("a") ?? [];
    found.push(name);
  }
  return groups.size;
}
