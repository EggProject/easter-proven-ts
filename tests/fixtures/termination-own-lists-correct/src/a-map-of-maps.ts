// A Map of Maps.
export function f(names: ReadonlySet<string>): Map<string, Map<string, number>> {
  const groups = new Map<string, Map<string, number>>();
  for (const name of names) {
    const group = groups.get("a") ?? new Map<string, number>();
    group.set(name, 1);
    groups.set("a", group);
  }
  return groups;
}
