// The function itself makes both fields of its parameter one list.
interface Page {
  items: string[];
  names: string[];
}
export function walk(page: Page): void {
  page.names = page.items;
  for (const entry of page.items) {
    page.names.push(entry);
  }
}
export function run(): void {
  walk({ items: ["a"], names: [] });
}
