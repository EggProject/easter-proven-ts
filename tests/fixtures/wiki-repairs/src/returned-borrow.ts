export function sortNames(names: readonly string[]): string[] {
  const sorted = [...names];
  sorted.sort();
  return sorted;
}
