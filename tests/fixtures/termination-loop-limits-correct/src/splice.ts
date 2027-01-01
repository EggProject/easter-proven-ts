export function splice(from: readonly string[]): number {
  const rest = [...from];
  while (rest.length > 0) {
    rest.splice(0, 1);
  }
  return rest.length;
}
export const probe = (): unknown => splice(["a"]);
