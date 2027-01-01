export function sliceZero(from: readonly string[]): number {
  let rest = [...from];
  while (rest.length > 0) {
    rest = rest.slice(0);
  }
  return 1;
}
export const probe = (): unknown => sliceZero(["a"]);
