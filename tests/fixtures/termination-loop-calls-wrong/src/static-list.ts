class Tool {
  static readonly all: number[] = [1];
  static add(value: number): number {
    return Tool.all.push(value);
  }
}
export function staticList(items: number[]): number {
  let n = 0;
  for (const item of items) {
    void Tool.add(item);
  }
  return n;
}
export const probe = (): number => staticList(Tool.all);
