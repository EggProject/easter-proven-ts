export function patternInBranch(from: readonly string[]): number {
  let rest: readonly string[] = from;
  while (rest.length > 0) {
    const [first, ...others] = rest;
    if (first === "b") {
      rest = others;
    }
  }
  return 1;
}
export const probe = (): unknown => patternInBranch(["a"]);
