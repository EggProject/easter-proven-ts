export function pushCall(items: number[]): number {
  let n = 0;
  for (const item of items) {
    void Array.prototype.push.call(items, item);
  }
  return n;
}
export const probe = (): number => pushCall([1]);
