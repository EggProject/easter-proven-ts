type Person = { name: string };

// A mutable array or object without a library contract has one holder too:
// its TypeScript type is a condition the prover relies on.

let lastPerson: Person | undefined = undefined;

export function returnsNames(names: string[]): string[] {
  return names;
}

export function storesAPerson(person: Person): void {
  lastPerson = person;
}

export function returnsInANewObject(names: string[]): { names: string[] } {
  return { names };
}
