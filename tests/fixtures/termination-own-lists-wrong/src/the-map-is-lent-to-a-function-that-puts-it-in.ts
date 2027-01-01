// The Map is lent to a function that puts it in.
function put(groups: Map<string, string[]>, names: string[]): void {
  groups.set("a", names);
}
export function f(names: string[]): number {
  const groups = new Map<string, string[]>();
  put(groups, names);
  for (const name of names) {
    const found = groups.get("a") ?? [];
    found.push(name);
    groups.set("a", found);
  }
  return groups.size;
}
