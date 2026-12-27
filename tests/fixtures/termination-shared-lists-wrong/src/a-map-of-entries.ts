// The constructor of Map gets the walked list as a value.
export function run(): void {
  const list: string[] = ["a"];
  const groups: Map<string, string[]> = new Map([["a", list]]);
  for (const entry of list) {
    groups.get("a")?.push(entry);
  }
}
