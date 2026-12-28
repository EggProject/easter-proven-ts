export function spliceNothing(from: readonly string[]): number {
  const rest = [...from];
  while (rest.length > 0) {
    (rest as unknown as { splice(): void }).splice();
  }
  return 1;
}
export const probe = (): unknown => spliceNothing(["a"]);
