// Set is taken without a call.
export function f(names: string[]): number {
  const groups = new Map<string, string[]>();
  const put = groups.set.bind(groups);
  put("a", names);
  for (const name of names) {
    groups.get("a")?.push(name);
  }
  return groups.size;
}
