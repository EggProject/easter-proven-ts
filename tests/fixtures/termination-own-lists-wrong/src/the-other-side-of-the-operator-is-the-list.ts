// The other side of the operator is the list.
export function f(names: string[]): number {
  const groups = new Map<string, string[]>();
  for (const name of names) {
    const found = groups.get("a") ?? names;
    found.push(name);
  }
  return groups.size;
}
