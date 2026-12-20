import type { Owned } from "@easter-proven-ts/types";

let lastCounter: Counter | undefined = undefined;

// this is an implicit parameter of a method, borrowed by default.

class Counter {
  count = 0;
  names: string[] = [];

  // CP403: a borrowed this is returned.
  self(): Counter {
    return this;
  }

  // CP403: a borrowed this is stored where it outlives the call.
  remember(): void {
    lastCounter = this;
  }

  // CP402: a borrowed this cannot move into a function that runs later.
  later(): void {
    setTimeout((): void => {
      this.count = 1;
    }, 0);
  }

  // CP403: this and a part of it are lent to one call that can change them.
  merge(names: string[]): void {
    this.names.splice(0);
    names.splice(0);
  }

  mergeOwnNames(): void {
    this.merge(this.names);
  }

  close(this: Owned<Counter>): number {
    return this.count;
  }
}

// CP401: the receiver moved into the Owned this parameter of close.

export function closedTwice(counter: Owned<Counter>): number {
  counter.close();
  return counter.close();
}

// CP404: Owned is written outside the type annotation of a parameter.

export type Shelf = { counter: Owned<Counter> };
