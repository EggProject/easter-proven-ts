export function run(values: readonly number[], order: any): readonly number[] {
  return values.toSorted(order);
}
