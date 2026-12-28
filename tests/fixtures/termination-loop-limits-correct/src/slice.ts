export function slice(from: readonly string[]): number {
  let rest = [...from];
  while (rest.length > 0) {
    rest = rest.slice(1);
  }
  return rest.length;
}
export const probe = (): unknown => slice(["a"]);
