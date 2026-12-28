class Tool {
  add(all: number[], value: number): void {
    all.push(value);
  }
}
export function methodPushesArgument(items: number[]): number {
  const tool = new Tool();
  let n = 0;
  for (const item of items) {
    tool.add(items, item);
  }
  return n;
}
export const probe = (): number => methodPushesArgument([1]);
