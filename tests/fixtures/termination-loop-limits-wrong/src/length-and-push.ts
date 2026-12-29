export function lengthAndPush(from: readonly string[]): number {
  const rest = [...from];
  while (rest.length > 0) {
    rest.length -= 1;
    rest.push("a");
  }
  return 1;
}
export const probe = (): unknown => lengthAndPush(["a"]);
