export function genericInside<List extends readonly unknown[]>(lists: readonly List[]): string[] {
  const count: string[] = [];
  for (const list of lists) {
    for (const item of list) {
      if (item === null) {
        count.push("b");
      }
    }
  }
  return count;
}
export const probe = (): unknown => genericInside([[1]]);
