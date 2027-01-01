// A pattern gives the variable the list.
export function f(names: string[]): number {
  const groups = new Map<string, string[]>();
  for (const name of names) {
    let found = groups.get("a") ?? [];
    [found] = [names];
    found.push(name);
  }
  return groups.size;
}
