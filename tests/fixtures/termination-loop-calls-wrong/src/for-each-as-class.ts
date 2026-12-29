class Walk {
  forEach(run: (value: number) => void): void {}
}
export function forEachAsClass(items: number[], walk: Walk): number {
  let n = 0;
  for (const item of items) {
    walk.forEach((value: number): void => {
      items.push(value);
    });
    void item;
  }
  return n;
}
export const probe = (): number => forEachAsClass([1], [1]);
