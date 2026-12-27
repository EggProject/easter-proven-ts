// call gives an object with the walked list as this.
function put(
  this: { readonly items: string[] },
  list: readonly string[],
): void {
  for (const entry of list) {
    this.items.push(entry);
  }
}
export function run(): void {
  const list: string[] = ["a"];
  put.call({ items: list }, list);
}
