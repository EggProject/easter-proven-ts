class Tool {
  static add(all: number[], value: number): number {
    return all.push(value);
  }
}
export function staticMethod(items: number[]): number {
  let n = 0;
  for (const item of items) {
    void Tool.add(items, item);
  }
  return n;
}
export const probe = (): number => staticMethod([1]);
