// The Set holds the walked list.
export function run(): void {
  const list: string[] = ["a"];
  const lists: Set<string[]> = new Set([list]);
  for (const one of lists) {
    for (const entry of list) {
      one.push(entry);
    }
  }
}
