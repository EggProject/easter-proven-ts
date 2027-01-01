// A parameter that gets the group later.
export function f(names: string[]): number {
  const groups = new Map<string, string[]>();
  groups.set("a", ["a"]);
  names = groups.get("a") ?? [];
  for (const name of names) {
    const found = groups.get("a") ?? [];
    found.push(name);
  }
  return groups.size;
}
