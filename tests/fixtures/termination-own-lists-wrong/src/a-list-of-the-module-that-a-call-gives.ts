// A function puts the elements of its parameter into a list of the module, and a call
// gives it this list.
const passed: number[] = [1];
const renamed: number[] = [1];
const second = renamed;
const given: number[] = [1];
const called: number[] = [1];
const chosen: number[] = [1];
const other: number[] = [1];
const missing: number[] = [1];
const assigned: number[] = [1];
const indexed: number[] = [1];
const read: number[] = [1];
const held: number[] = [1];
const holder = {
  get values(): number[] {
    return held;
  },
};

function storePassed(values: readonly number[]): void {
  for (const value of values) {
    passed.push(value);
  }
}

function pass(values: readonly number[]): void {
  storePassed(values);
}

export function usePassed(): void {
  pass(passed);
}

function storeRenamed(values: readonly number[]): void {
  for (const value of values) {
    renamed.push(value);
  }
}

export function useRenamed(): void {
  storeRenamed(second);
}

function storeGiven(values: readonly number[]): void {
  for (const value of values) {
    given.push(value);
  }
}

export function useGiven(): void {
  [given].forEach(storeGiven);
}

function storeCalled(values: readonly number[]): void {
  for (const value of values) {
    called.push(value);
  }
}

export function useCalled(): void {
  storeCalled.call(undefined, called);
}

function storeChosen(values: readonly number[]): void {
  for (const value of values) {
    chosen.push(value);
  }
}

export function useChosen(isOther: boolean): void {
  storeChosen(isOther ? other : chosen);
}

function storeMissing(values: readonly number[] = missing): void {
  for (const value of values) {
    missing.push(value);
  }
}

export function useMissing(): void {
  storeMissing();
}

export function storeAssigned(values: readonly number[]): void {
  values = assigned;
  for (const value of values) {
    assigned.push(value);
  }
}

function storeByIndex(values: readonly number[]): void {
  for (let index = 0; index < values.length; index++) {
    indexed.push(index);
  }
}

export function useIndexed(): void {
  storeByIndex(indexed);
}

function fill(target: number[]): void {
  for (let index = 0; index < read.length; index++) {
    target.push(index);
  }
}

export function useRead(): void {
  fill(read);
}

function storeHeld(values: readonly number[]): void {
  for (const value of values) {
    held.push(value);
  }
}

export function useHeld(): void {
  storeHeld(holder.values);
}
