type Box = { items: number[] };
class Tool {
  add(box: Box, value: number): void {
    box.items.push(value);
  }
}
export function methodPushesFieldOfArgument(box: Box): number {
  const tool = new Tool();
  let n = 0;
  for (const item of box.items) {
    tool.add(box, item);
  }
  return n;
}
export const probe = (): number => methodPushesFieldOfArgument({ items: [1] });
