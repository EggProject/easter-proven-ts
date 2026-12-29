export function patternChanged(from: readonly string[]): number {
  let rest: readonly string[] = from;
  while (rest.length > 0) {
    const [, ...others] = rest;
    others.push("a");
    rest = others;
  }
  return 1;
}
export const probe = (): unknown => patternChanged(["a"]);
