const isZero = function (this: void, value: number, other: number): boolean {
  return other === 1 || value === 0;
};
export function f(): void {
  const all = new Set<number>([1]);
  for (const value of all) {
    if (isZero(value, 0)) {
      break;
    }
    all.add(value + 1);
  }
}
