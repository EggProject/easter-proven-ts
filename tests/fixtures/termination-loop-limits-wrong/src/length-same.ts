export function lengthSame(from: readonly string[]): number {
  const rest = [...from];
  while (rest.length > 0) {
    rest.length = rest.length;
  }
  return 1;
}
export const probe = (): unknown => lengthSame(["a"]);
