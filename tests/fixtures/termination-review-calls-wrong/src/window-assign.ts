export function replace(): void {
  Object.assign(window, { Math: { min: (): number => Infinity } });
}
export function count(start: number): number {
  let last = 0;
  for (let index = 0; index < Math.min(start, 10); index++) {
    last = index;
  }
  return last;
}
