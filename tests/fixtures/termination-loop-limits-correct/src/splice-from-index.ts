export function spliceFromIndex(from: readonly string[]): number {
  const rest = [...from];
  while (rest.length > 0) {
    rest.splice(0);
  }
  return rest.length;
}
export const probe = (): unknown => spliceFromIndex(["a"]);
