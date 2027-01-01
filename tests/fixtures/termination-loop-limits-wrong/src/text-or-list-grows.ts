export function textOrListGrows(list: string[] | string): number {
  let count = 0;
  for (let index = 0; index < list.length; index++) {
    if (typeof list !== "string") {
      list.push("a");
    }
    count = 1;
  }
  return count;
}
export const probe = (): unknown => textOrListGrows(["a"]);
