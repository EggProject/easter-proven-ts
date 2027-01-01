// A Map of the caller.
export function f(names: readonly string[], groups: Map<string, string[]>): void {
  for (const name of names) {
    const found = groups.get("a") ?? [];
    found.push(name);
    groups.set("a", found);
  }
}
