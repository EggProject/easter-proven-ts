class Tool {
  items: number[] = [1];
  async step(value: number): Promise<void> {
    this.items.push(value);
  }
}
export function asyncMethod(tool: Tool): number {
  let n = 0;
  for (const item of tool.items) {
    void tool.step(item);
  }
  return n;
}
export const probe = (): number => asyncMethod(new Tool());
