async function f(items: number[], wait: () => Promise<number>): Promise<number> {
  for (const item of items) {
    if (item > 1) {
      return await wait();
    }
    if (item < 0) {
      const found = await wait();
      if (found > 1) {
        return 1;
      } else {
        break;
      }
    }
  }
  return 0;
}
void f([1, 2], (): Promise<number> => Promise.resolve(3));

export {};
