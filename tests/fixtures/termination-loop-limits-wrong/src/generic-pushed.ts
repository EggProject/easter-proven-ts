export function genericPushed<List extends number[]>(list: List): number {
  let count = 0;
  for (const item of list) {
    list.push(item);
    count = 1;
  }
  return count;
}
export const probe = (): unknown => genericPushed([1]);
