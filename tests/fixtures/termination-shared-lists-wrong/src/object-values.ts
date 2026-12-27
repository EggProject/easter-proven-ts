// Object.values gives the walked list.
export function run(): void {
  const list: string[] = ["a"];
  const record: Record<string, string[]> = { a: list };
  for (const group of Object.values(record)) {
    for (const entry of list) {
      group.push(entry);
    }
  }
}
