export function spliceAtEnd(from: readonly string[]): number {
  const rest = [...from];
  while (rest.length > 0) {
    rest.splice(rest.length, 1);
  }
  return 1;
}
export const probe = (): unknown => spliceAtEnd(["a"]);
