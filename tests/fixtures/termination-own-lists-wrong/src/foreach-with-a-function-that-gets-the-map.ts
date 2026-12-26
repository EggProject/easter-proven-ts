// ForEach with a function that gets the Map.
function put(list: string[], key: string, all: Map<string, string[]>): void {
  all.set(key, kept);
}
const kept: string[] = ["a"];
export function f(names: string[]): number {
  const groups = new Map<string, string[]>();
  groups.set("a", []);
  groups.forEach(put);
  for (const name of names) {
    groups.get("a")?.push(name);
  }
  return groups.size;
}
export function g(): void {
  f(kept);
}
