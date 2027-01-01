export function genericAlias<List extends readonly number[]>(list: List, same: number[]): number {
  let count = 0;
  for (const item of list) {
    same.push(item);
    count = 1;
  }
  return count;
}
export const probe = (): unknown =>
  (() => {
    const all = [1];
    return genericAlias(all, all);
  })();
