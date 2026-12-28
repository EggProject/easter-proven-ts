export function length(from: readonly string[]): number {
  const rest = [...from];
  while (rest.length > 0) {
    rest.length -= 1;
  }
  return rest.length;
}
export const probe = (): unknown => length(["a"]);
