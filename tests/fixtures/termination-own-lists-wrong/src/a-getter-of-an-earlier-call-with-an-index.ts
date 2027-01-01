// A getter of an earlier call with an index.
export function f(
  names: readonly string[],
  box: { readonly price: number },
): { list: string[]; readonly price: number } {
  const own: string[] = ["a"];
  const made = {
    list: own,
    get price(): number {
      own.push("b");
      return 1;
    },
  };
  let last = 0;
  for (let index = 0; index < names.length; index++) {
    last = box.price;
  }
  return made;
}
