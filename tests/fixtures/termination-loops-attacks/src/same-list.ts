// The two names of each loop can hold one list, although their types differ.
interface Basket {
  readonly prices: number[];
}

export function neverList(basket: Basket): void {
  const empty: never[] = [];
  const baskets: Basket[] = empty;
  const counts: number[] = empty;
  baskets.push(basket);
  for (const item of baskets) {
    counts.push(1);
  }
}

export function unionAbove(basket: Basket): void {
  const baskets: Basket[] = [basket];
  const both: (number | Basket)[] = baskets;
  for (const item of baskets) {
    both.push(1);
  }
}

// The call gives one list to both parameters, and the rules of ownership say so.
function fills(baskets: Basket[], both: (number | Basket)[]): void {
  for (const item of baskets) {
    both.push(1);
  }
}

export function givesTwice(basket: Basket): void {
  const list: Basket[] = [basket];
  fills(list, list);
}

// These calls hide the arguments from the rules of ownership.
export function calledByCall(values: readonly number[], target: number[]): void {
  for (const value of values) {
    target.push(value);
  }
}

export function hidesArguments(): void {
  const list = [1];
  calledByCall.call(undefined, list, list);
}

function givenAway(values: readonly number[], target: number[]): void {
  for (const value of values) {
    target.push(value);
  }
}

export const runs: readonly ((values: readonly number[], target: number[]) => void)[] = [givenAway];

export function byDefault(values: number[], target: number[] = values): void {
  for (const value of values) {
    target.push(value);
  }
}

// A method can be written although it is private, and a private list can be the
// one that the loop reads.
export class Replaced {
  readonly #parts: number[] = [1];

  private add(value: number): void {
    this.#parts.push(value);
  }

  public replace(add: (value: number) => void): void {
    this.add = add;
  }

  public addAll(values: readonly number[]): void {
    for (const value of values) {
      this.add(value);
    }
  }

  public addSame(): void {
    for (const part of this.#parts) {
      this.#parts.push(part);
    }
  }
}

// The text of the object fills the list inside console.log.
export function shows(): void {
  const names: string[] = ["first"];
  const shown = {
    toString: (): string => {
      names.push("more");
      return "";
    },
  };
  for (const name of names) {
    console.log("%s", shown, name);
  }
}
