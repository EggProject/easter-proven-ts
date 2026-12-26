// A Map of the module, whose list the caller gives.
const groups = new Map<string, string[]>();
function group(names: readonly string[]): void {
  for (const name of names) {
    const found = groups.get("a") ?? [];
    found.push(name);
    groups.set("a", found);
  }
}
export function f(): void {
  group(["a"]);
  group(groups.get("a") ?? []);
}
