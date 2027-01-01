// Grouping with an assignment.
export function f(names: readonly string[]): Map<string, string[]> {
  const groups = new Map<string, string[]>();
  for (let index = 0; index < names.length; index++) {
    const key = "a";
    let group = groups.get(key);
    group ??= [];
    groups.set(key, group);
    group.push("b");
  }
  return groups;
}
