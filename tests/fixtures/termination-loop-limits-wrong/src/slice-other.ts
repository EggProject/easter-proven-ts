export function sliceOther(from: readonly string[]): number {
  let rest = [...from];
  while (rest.length > 0) {
    rest = from.slice(1);
  }
  return 1;
}
export const probe = (): unknown => sliceOther(["a", "b"]);
