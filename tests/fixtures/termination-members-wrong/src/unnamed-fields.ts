// The object has a getter that the type of the parameter does not name. A copy of an
// object reads every field that it has, and Record<string, number> names none. Another
// program can give each function the list and the object of this file.

export const names: string[] = ["price"];

export const literal = {
  tare: 1,
  brand: "a",
  get price(): number {
    names.push("price");
    return 1;
  },
};

export function byName(from: readonly string[], prices: Readonly<Record<string, number>>): number {
  let last = 0;
  for (const name of from) {
    last = prices[name] ?? 0;
  }
  return last;
}

export function byNameWithAnIndex(
  from: readonly string[],
  prices: Readonly<Record<string, number>>,
  name: string,
): number {
  let last = 0;
  for (let index = 0; index < from.length; index++) {
    last = prices[name] ?? 0;
  }
  return last;
}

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

export const failures: string[] = ["a"];

// An object of the project can have a type of the library.
export const failure = {
  name: "a",
  get message(): string {
    failures.push("message");
    return "";
  },
};

export function byTypeOfTheLibrary(from: readonly string[], error: Error): string {
  let last = "";
  for (const _name of from) {
    last = error.message;
  }
  return last;
}
