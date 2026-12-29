export function lengthMinus(from: readonly string[]): number {
  const rest = [...from];
  while (rest.length > 0) {
    rest.length = rest.length - 1;
  }
  return rest.length;
}
export const probe = (): unknown => lengthMinus(["a"]);
