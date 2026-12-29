export function textGrows(start: string | readonly string[]): number {
  let list = start;
  let count = 0;
  for (let index = 0; index < list.length; index++) {
    list = [...list, "a"];
    count = 1;
  }
  return count;
}
export const probe = (): unknown => textGrows("a");
