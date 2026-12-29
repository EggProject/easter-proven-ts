export function patternAll(from: readonly string[]): number {
  let rest: readonly string[] = from;
  while (rest.length > 0) {
    const [...others] = rest;
    rest = others;
  }
  return 1;
}
export const probe = (): unknown => patternAll(["a"]);
