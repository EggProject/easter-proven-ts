// A getter of an earlier call.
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
  for (const name of names) {
    last = box.price;
  }
  return made;
}
