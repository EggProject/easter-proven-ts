export function pattern(from: readonly string[]): number {
  let rest: readonly string[] = from;
  while (rest.length > 0) {
    const [, ...others] = rest;
    rest = others;
  }
  return rest.length;
}
export const probe = (): unknown => pattern(["a"]);
