export function patternAssignment(from: readonly string[]): number {
  let first: string | undefined;
  let rest: string[] = [...from];
  while (rest.length > 0) {
    [first, ...rest] = rest;
  }
  return first === undefined ? 1 : 0;
}
export const probe = (): unknown => patternAssignment(["a"]);
