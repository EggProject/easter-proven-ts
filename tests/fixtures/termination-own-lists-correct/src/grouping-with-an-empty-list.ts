// Grouping with an empty list.
export function f(names: readonly string[]): Map<string, string[]> {
  const groups: Map<string, string[]> = new Map();
  for (const name of names) {
    const key = name.slice(0, 1);
    const group = groups.get(key) ?? [];
    group.push(name);
    groups.set(key, group);
  }
  return groups;
}
