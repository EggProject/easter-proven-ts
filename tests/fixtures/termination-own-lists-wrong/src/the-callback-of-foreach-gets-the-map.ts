// The callback of forEach gets the Map.
export function f(names: string[]): number {
  const groups = new Map<string, string[]>();
  groups.set("a", []);
  groups.forEach((list: string[], key: string, all: Map<string, string[]>): void => {
    all.set("a", names);
  });
  for (const name of names) {
    const found = groups.get("a") ?? [];
    found.push(name);
  }
  return groups.size;
}
