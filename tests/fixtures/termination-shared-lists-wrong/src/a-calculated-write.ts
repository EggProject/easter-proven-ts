// The calculated name can write the walked list to the other field.
interface Page {
  items: string[];
  names: string[];
}
export function walk(page: Page, key: "items" | "names"): void {
  page[key] = page.items;
  for (const entry of page.items) {
    page.names.push(entry);
  }
}
export function run(): void {
  walk({ items: ["a"], names: [] }, "names");
}
