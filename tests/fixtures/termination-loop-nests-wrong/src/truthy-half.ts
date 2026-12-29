export function truthyHalf(start: number): number {
  let value = start;
  while (value) {
    value--;
  }
  return value;
}
export const probe = (): unknown => truthyHalf(0.5);
