export function cloneReplaced(items: { readonly a: number }[]): void {
  for (const item of items) {
    void structuredClone(item);
  }
}
export const probe = (): void => {
  const items = [{ a: 1 }];
  globalThis.structuredClone = ((value: unknown): unknown => {
    items.push({ a: 1 });
    return value;
  }) as typeof structuredClone;
  cloneReplaced(items);
};
