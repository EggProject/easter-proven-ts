export function patternSame(): number {
  let value = 4;
  while (value > 0) {
    [value] = [value];
  }
  return value;
}
export const probe = (): unknown => patternSame();
