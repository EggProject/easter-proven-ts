export function sliceLast(from: readonly string[]): number {
  let rest = [...from];
  while (rest.length > 0) {
    rest = rest.slice(-1);
  }
  return 1;
}
export const probe = (): unknown => sliceLast(["a", "b"]);
