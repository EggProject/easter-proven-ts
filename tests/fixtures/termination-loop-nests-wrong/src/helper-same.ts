const less = (value: number): number => value - 0;
export function helperSame(): number {
  let value = 4;
  while (value > 0) {
    value = less(value);
  }
  return value;
}
export const probe = (): unknown => helperSame();
