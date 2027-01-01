type Options = { readonly cause: unknown };
export function errorCauseGetter(items: Options[]): number {
  let n = 0;
  for (const item of items) {
    void new Error("x", item).message.length;
  }
  return n;
}
export const probe = (): number => {
  const items: Options[] = [];
  items.push({
    get cause(): unknown {
      items.push(items[0]!);
      return 1;
    },
  });
  return errorCauseGetter(items);
};
