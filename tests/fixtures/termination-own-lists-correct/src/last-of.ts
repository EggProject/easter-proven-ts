// The type names no field, so every getter of the program counts.
export function lastOf(
  names: readonly string[],
  amounts: Readonly<Record<string, number>>,
): number {
  let last = 0;
  for (const name of names) {
    last = amounts[name] ?? 0;
  }
  return last;
}
