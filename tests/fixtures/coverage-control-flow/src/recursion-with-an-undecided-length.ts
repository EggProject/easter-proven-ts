// Both functions end. `total` gives one element for the first two, and the proof would need an
// upper bound of the length. `different` removes at least its first element, and the proof would
// need that the function of `filter` refuses it.
export function total(...values: readonly number[]): number {
  const [first, second, ...later] = values;
  if (first === undefined) {
    return 0;
  }
  return second === undefined ? first : total(first + second, ...later);
}
export function different(values: readonly string[]): number {
  const first = values.at(0);
  return first === undefined ? 0 : 1 + different(values.filter((value: string): boolean => value !== first));
}
export function differentWrong(values: readonly number[]): number {
  const first = values.at(0);
  return first === undefined ? 0 : 1 + differentWrong(values.filter((value: number): boolean => value !== first));
}
