export function spliceNone(from: readonly string[]): number {
  const rest = [...from];
  while (rest.length > 0) {
    rest.splice(0, 0);
  }
  return 1;
}
export const probe = (): unknown => spliceNone(["a"]);
