type Person = { name: string };

// A mutable array or object without a library contract has one holder too:
// its TypeScript type is a condition the prover relies on.

let lastPerson: Person | undefined = undefined;

function storePerson(person: Person): void {
  lastPerson = person;
}

export function renamedAfterStoring(): string {
  const person: Person = { name: "Ada" };
  storePerson(person);
  person.name = "Grace";
  return person.name;
}

const sharedNames: string[] = [];

export function returnsTheSharedNames(): string[] {
  return sharedNames;
}

export function returnsInANewObject(): { names: string[] } {
  return { names: sharedNames };
}
