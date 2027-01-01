// The list is held by the Map and read.
export function f(): number {
  const groups = new Map<string, string[]>();
  groups.set("a", ["a"]);
  const names = groups.get("a") ?? [];
  for (const name of names) {
    const found = groups.get("a") ?? [];
    found.push(name);
  }
  return groups.size;
}
