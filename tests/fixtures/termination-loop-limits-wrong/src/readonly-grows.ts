export function readonlyGrows(list: Readonly<number[]>, same: number[]): number {
  let count = 0;
  for (let index = 0; index < list.length; index++) {
    same.push(1);
    count = 1;
  }
  return count;
}
export const probe = (): unknown =>
  (() => {
    const all = [1];
    return readonlyGrows(all, all);
  })();
