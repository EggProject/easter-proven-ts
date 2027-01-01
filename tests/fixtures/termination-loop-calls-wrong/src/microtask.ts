export async function microtask(items: number[]): Promise<number> {
  let n = 0;
  for (const item of items) {
    queueMicrotask((): void => {
      items.push(1);
    });
    await Promise.resolve();
    void item;
  }
  return n;
}
export const probe = (): Promise<number> => microtask([1]);
