export function groupByCallback(items: string[]): number {
  let n = 0;
  for (const item of items) {
    void Object.keys(
      Object.groupBy([item], (text: string): string => {
        items.push(text);
        return text;
      }),
    ).length;
  }
  return n;
}
export const probe = (): number => groupByCallback(["a"]);
