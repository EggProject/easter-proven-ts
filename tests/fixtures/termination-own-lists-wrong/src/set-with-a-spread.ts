// Set with a spread.
export function f(names: string[], entry: [string, string[]]): number {
  const groups = new Map<string, string[]>();
  groups.set(...entry);
  for (const name of names) {
    groups.get("a")?.push(name);
  }
  return groups.size;
}

export function give(names: string[]): number {
  return f(names, ["a", names]);
}
