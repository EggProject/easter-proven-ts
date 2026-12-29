class Tool {
  items: number[] = [1];
  step(value: number): number {
    return value;
  }
}
export function methodAssigned(tool: Tool): number {
  let n = 0;
  for (const item of tool.items) {
    void tool.step(item);
  }
  return n;
}
export const probe = (): number => {
  const tool = new Tool();
  tool.step = (value: number): number => tool.items.push(value);
  return methodAssigned(tool);
};
