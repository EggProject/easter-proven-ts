// Grouping without a variable.
export function f(names: readonly string[]): Map<string, string[]> {
  const groups = new Map<string, string[]>();
  for (const name of names) {
    const key = name.slice(0, 1);
    if (!groups.has(key)) {
      groups.set(key, []);
    }
    groups.get(key)?.push(name);
  }
  return groups;
}
