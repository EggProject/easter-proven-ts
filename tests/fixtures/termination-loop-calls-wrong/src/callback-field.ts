class Tool {
  constructor(readonly run: (value: number) => number) {}
  step(value: number): number {
    return this.run(value);
  }
}
export function callbackField(items: number[], tool: Tool): number {
  let n = 0;
  for (const item of items) {
    void tool.step(item);
  }
  return n;
}
export const probe = (): number => {
  const items = [1];
  return callbackField(items, new Tool((value: number): number => items.push(value)));
};
