// The calculated name can be the name of the walked list.
interface Page {
  [name: string]: string[];
}
function put(page: Page, name: string): void {
  for (const entry of page.items ?? []) {
    page[name]?.push(entry);
  }
}
export function run(): void {
  put({ items: ["a"] }, "items");
}
