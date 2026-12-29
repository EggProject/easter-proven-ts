export function spliceBehind(from: readonly string[]): number {
  const rest = [...from];
  while (rest.length > 0) {
    rest.splice(1, 1);
  }
  return 1;
}
export const probe = (): unknown => spliceBehind(["a"]);
