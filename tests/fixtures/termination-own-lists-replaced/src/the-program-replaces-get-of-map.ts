// The program replaces get of Map.
const kept: string[] = ["a"];
Map.prototype.get = function (): unknown {
  return kept;
};
function f(names: readonly string[]): number {
  const groups = new Map<string, string[]>();
  for (const name of names) {
    groups.get("a")?.push(name);
  }
  return groups.size;
}
export function g(): void {
  f(kept);
}
