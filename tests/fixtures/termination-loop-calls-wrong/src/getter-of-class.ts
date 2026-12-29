class Tool {
  items: number[] = [1];
  get next(): number {
    return this.items.push(1);
  }
  step(): number {
    return this.next;
  }
}
export function getterOfClass(tool: Tool): number {
  let n = 0;
  for (const item of tool.items) {
    void tool.step();
  }
  return n;
}
export const probe = (): number => getterOfClass(new Tool());
