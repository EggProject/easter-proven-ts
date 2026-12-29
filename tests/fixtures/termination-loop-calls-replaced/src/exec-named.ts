function own(this: RegExp, text: string): null {
  list.push(this);
  return null;
}
const list: RegExp[] = [];
export function execNamed(items: RegExp[]): number {
  let count = 0;
  for (const item of items) {
    void item.test("a");
    count = 1;
  }
  return count;
}
export const probe = (): number => {
  const found = /a/gu;
  found.exec = own;
  list.push(found);
  return execNamed(list);
};
