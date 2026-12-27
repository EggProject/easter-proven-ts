// The object has a getter that the type of the parameter does not name. A copy of an
// object reads every field that it has. Only another program gives each function the list
// and the object of this file.

export const names: string[] = ["price"];

export const literal = {
  tare: 1,
  brand: "a",
  get price(): number {
    names.push("price");
    return 1;
  },
};

export function bySpread(from: readonly string[], box: { readonly tare: number }): number {
  let last = 0;
  for (const _name of from) {
    const copy = { ...box };
    last = copy.tare;
  }
  return last;
}

export function bySpreadWithAnIndex(from: readonly string[], box: { readonly tare: number }): number {
  let last = 0;
  for (let index = 0; index < from.length; index++) {
    const copy = { ...box };
    last = copy.tare;
  }
  return last;
}

export function byRest(
  from: readonly string[],
  box: { readonly tare: number; readonly brand: string },
): string {
  let last = "";
  for (const _name of from) {
    const { tare, ...rest } = box;
    last = `${rest.brand}${tare}`;
  }
  return last;
}

export function byRestWithAnIndex(
  from: readonly string[],
  box: { readonly tare: number; readonly brand: string },
): string {
  let last = "";
  for (let index = 0; index < from.length; index++) {
    const { tare, ...rest } = box;
    last = `${rest.brand}${tare}`;
  }
  return last;
}
