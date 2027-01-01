class Tool {
  items: number[] = [1];
  get step(): (value: number) => number {
    return (value: number): number => this.items.push(value);
  }
}
export function accessorFieldMethod(tool: Tool): number {
  let n = 0;
  for (const item of tool.items) {
    void tool.step(item);
  }
  return n;
}
export const probe = (): number => accessorFieldMethod(new Tool());
