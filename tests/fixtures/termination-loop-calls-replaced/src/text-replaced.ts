export function textReplaced(items: { readonly a: number }[]): void {
  for (const item of items) {
    void String(item.a);
  }
}
export const probe = (): void => {
  const items = [{ a: 1 }];
  Reflect.set(globalThis, "String", (value: unknown): string => {
    items.push({ a: 1 });
    return `${typeof value}`;
  });
  textReplaced(items);
};
