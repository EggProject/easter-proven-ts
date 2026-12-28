export function patternOther(from: readonly string[]): number {
  let rest: readonly string[] = from;
  while (rest.length > 0) {
    const [, ...others] = from;
    rest = others;
  }
  return 1;
}
export const probe = (): unknown => patternOther(["a", "b"]);
