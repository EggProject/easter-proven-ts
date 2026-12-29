export function lengthHalf(from: readonly string[]): number {
  const rest = [...from];
  while (rest.length > 0) {
    rest.length = Math.ceil(rest.length / 2);
  }
  return 1;
}
export const probe = (): unknown => lengthHalf(["a"]);
