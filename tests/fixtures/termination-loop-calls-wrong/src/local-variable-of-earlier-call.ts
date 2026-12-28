class Tool {
  run: (value: number) => number = (value: number): number => value;
  step(value: number): number {
    return this.run(value);
  }
}
const tool = new Tool();
export function localVariableOfEarlierCall(items: number[], isFirst: boolean): number {
  const mine = items;
  if (isFirst) {
    tool.run = (value: number): number => mine.push(value);
    return localVariableOfEarlierCall(items, false);
  }
  let n = 0;
  for (const item of mine) {
    void tool.step(item);
  }
  return n;
}
export const probe = (): number => localVariableOfEarlierCall([1], true);
