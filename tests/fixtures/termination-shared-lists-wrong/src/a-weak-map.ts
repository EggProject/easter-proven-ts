// The WeakMap holds the walked list.
export function run(): void {
  const list: string[] = ["a"];
  const key = {};
  const kept: WeakMap<object, string[]> = new WeakMap();
  kept.set(key, list);
  for (const entry of list) {
    kept.get(key)?.push(entry);
  }
}
