// The value of an assignment is the walked list.
export function run(): void {
  const list: string[] = ["a"];
  const first: { items: string[] } = { items: [] };
  const second = { items: (first.items = list) };
  for (const entry of list) {
    second.items.push(entry);
  }
}
