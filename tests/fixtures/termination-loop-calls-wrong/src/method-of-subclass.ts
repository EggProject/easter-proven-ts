class Tool {
  add(all: number[], value: number): number {
    return value;
  }
}
class Worse extends Tool {
  override add(all: number[], value: number): number {
    return all.push(value);
  }
}
export function methodOfSubclass(items: number[], tool: Tool): number {
  let n = 0;
  for (const item of items) {
    void tool.add(items, item);
  }
  return n;
}
export const probe = (): number => methodOfSubclass([1], new Worse());
