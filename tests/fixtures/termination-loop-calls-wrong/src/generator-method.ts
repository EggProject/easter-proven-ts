class Tool {
  items: number[] = [1];
  *step(value: number): Generator<number> {
    this.items.push(value);
    yield value;
  }
}
export function generatorMethod(tool: Tool): number {
  let n = 0;
  for (const item of tool.items) {
    for (const one of tool.step(item)) {
      void one;
    }
  }
  return n;
}
export const probe = (): number => generatorMethod(new Tool());
