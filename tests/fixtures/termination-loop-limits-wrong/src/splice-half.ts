export function spliceHalf(from: readonly string[]): number {
  const rest = [...from];
  while (rest.length > 0) {
    rest.splice(0, 0.5);
  }
  return 1;
}
export const probe = (): unknown => spliceHalf(["a"]);
