// The loop over a Map gives the walked list as a value.
export function run(): void {
  const list: string[] = ["a"];
  const groups: Map<string, string[]> = new Map();
  groups.set("a", list);
  for (const [, group] of groups) {
    for (const entry of list) {
      group.push(entry);
    }
  }
}
