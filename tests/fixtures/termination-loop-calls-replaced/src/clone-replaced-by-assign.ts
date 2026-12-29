export function cloneReplacedByAssign(items: { readonly a: number }[]): void {
  for (const item of items) {
    void structuredClone(item);
  }
}
export const probe = (): void => {
  const items = [{ a: 1 }];
  const own = (value: unknown): unknown => {
    items.push({ a: 1 });
    return value;
  };
  Object.assign(globalThis, { structuredClone: own });
  cloneReplacedByAssign(items);
};
