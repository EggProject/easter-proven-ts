// The program gives a function the list of the module that it fills.
export const stored: number[] = [1];
const renamed: number[] = [1];
const only: number[] = [1];
export { renamed as others };
export default only;

export function storeAll(values: readonly number[]): void {
  for (const value of values) {
    stored.push(value);
  }
}

export function storeRenamed(values: readonly number[]): void {
  for (const value of values) {
    renamed.push(value);
  }
}

export function storeOnly(values: readonly number[]): void {
  for (const value of values) {
    only.push(value);
  }
}

export function give(): void {
  storeAll(stored);
  storeRenamed(renamed);
  storeOnly(only);
}
