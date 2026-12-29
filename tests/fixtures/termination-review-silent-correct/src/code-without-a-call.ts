// The language runs a function of the object while the call reads a readonly list, and the function changes another one.
const names: string[] = ["a"];
const others: string[] = ["a"];

const meter = {
  tare: 1,
  get price(): number {
    others.push("b");
    return 1;
  },
  toString(): string {
    others.push("b");
    return "a";
  },
  [Symbol.iterator](): IterableIterator<number> {
    others.push("b");
    return [1].values();
  },
  [Symbol.dispose](): void {
    others.push("b");
  },
};

interface Priced {
  readonly tare: number;
  readonly price: number;
}

function byPattern(from: readonly string[], box: Priced): number {
  const { price } = box;
  return price + from.length;
}
function byParameter(from: readonly string[], { price }: Priced): number {
  return price + from.length;
}
function byAssignment(from: readonly string[], box: Priced): number {
  let price = 0;
  ({ price } = box);
  return price + from.length;
}
function bySpread(
  from: readonly string[],
  box: { readonly tare: number },
): number {
  const copy = { ...box };
  return copy.tare + from.length;
}
function byRest(from: readonly string[], box: Priced): number {
  const { tare, ...others } = box;
  return tare + from.length + Object.keys(others).length;
}
function byText(from: readonly string[], box: { toString(): string }): number {
  return `${box}`.length + from.length;
}
function byIterator(from: readonly string[], box: Iterable<number>): number {
  const [first] = box;
  return (first ?? 0) + from.length;
}
function byDisposal(from: readonly string[], box: Disposable): number {
  {
    using _held = box;
  }
  return from.length;
}

export function give(): number {
  let sum = 0;
  sum += byPattern(names, meter);
  sum += byParameter(names, meter);
  sum += byAssignment(names, meter);
  sum += bySpread(names, meter);
  sum += byRest(names, meter);
  sum += byText(names, meter);
  sum += byIterator(names, meter);
  sum += byDisposal(names, meter);
  return sum;
}

export default { give };
