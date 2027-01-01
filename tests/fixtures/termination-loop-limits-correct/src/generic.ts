export function generic<List extends readonly unknown[]>(list: List): number {
  let count = 0;
  for (const item of list) {
    if (item === null) {
      count = 1;
    }
  }
  return count;
}
export const probe = (): unknown => generic([1]);
