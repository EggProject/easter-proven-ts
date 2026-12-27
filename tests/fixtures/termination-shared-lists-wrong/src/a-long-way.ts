// The same behind five fields.
interface Deep {
  readonly a: {
    readonly b: {
      readonly c: {
        readonly d: { readonly e: { items: string[]; names: string[] } };
      };
    };
  };
}
export function walk(page: Deep): void {
  const end = page.a.b.c.d.e;
  end.names = end.items;
  for (const entry of page.a.b.c.d.e.items) {
    page.a.b.c.d.e.names.push(entry);
  }
}
export function run(): void {
  walk({ a: { b: { c: { d: { e: { items: ["a"], names: [] } } } } } });
}
