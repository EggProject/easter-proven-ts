export function mapWithPush(items: number[]): number {
  let n = 0;
  for (const item of items) {
    void [item].map(items.push as (value: number) => number, items).length;
  }
  return n;
}
export const probe = (): number => mapWithPush([1]);
