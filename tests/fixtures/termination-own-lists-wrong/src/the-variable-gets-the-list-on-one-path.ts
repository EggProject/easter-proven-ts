// The variable gets the list on one path.
export function f(names: string[]): number {
  const groups = new Map<string, string[]>();
  for (const name of names) {
    let found = groups.get("a") ?? [];
    if (name === "b") {
      found = names;
    }
    found.push(name);
    groups.set("a", found);
  }
  return groups.size;
}
