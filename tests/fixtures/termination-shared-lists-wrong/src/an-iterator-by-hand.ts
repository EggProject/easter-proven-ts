// A step of the iterator of a Map gives the walked list.
export function run(): void {
  const list: string[] = ["a"];
  const groups: Map<string, string[]> = new Map();
  groups.set("a", list);
  const step = groups.entries().next();
  const box = { items: step.done === true ? [] : step.value[1] };
  for (const entry of list) {
    box.items.push(entry);
  }
}
