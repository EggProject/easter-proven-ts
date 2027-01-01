// Grouping a Set.
export function f(names: ReadonlySet<string>): Map<string, Set<string>> {
  const groups = new Map<string, Set<string>>();
  for (const name of names) {
    const key = name.slice(0, 1);
    const group = groups.get(key) ?? new Set<string>();
    group.add(name + "x");
    groups.set(key, group);
  }
  return groups;
}
