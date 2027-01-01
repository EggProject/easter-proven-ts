export function genericInsidePushed<List extends number[]>(lists: readonly List[]): number {
  let count = 0;
  for (const list of lists) {
    for (const item of list) {
      list.push(item);
      count = 1;
    }
  }
  return count;
}
export const probe = (): unknown => genericInsidePushed([[1]]);
