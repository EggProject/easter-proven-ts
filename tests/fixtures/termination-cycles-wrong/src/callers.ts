// Callers whose value has a cycle, or for whose value nothing shows that it has none. The function that walks is right: the message stands at the argument. Every program has fields of its own, because the proof looks at every place of the program that writes a field with the name.

interface Late { readonly later: readonly Late[] }
function countLate(one: Late): number { return one.later.map(countLate).length; }
export function changedLater(): number {
  const later: Late[] = [];
  const one: Late = { later };
  later.push(one);
  return countLate(one); // CP200: the list changes after the object has it
}

interface Inner { readonly inside: readonly Inner[] }
function countInner(one: Inner): number { return one.inside.map(countInner).length; }
export function aroundACycle(): number {
  const inside: Inner[] = [];
  const cyclic: Inner = { inside };
  inside.push(cyclic);
  return countInner({ inside: [cyclic] }); // CP200: a new literal around a value with a cycle
}

interface Revived { readonly revived: readonly Revived[] }
function countRevived(one: Revived): number { return one.revived.map(countRevived).length; }
export function withReviver(text: string): number {
  const parsed: Revived = JSON.parse(text, (key: string, value: Revived): Revived => value);
  return countRevived(parsed); // CP200: the reviver can close a cycle
}

interface Taken { readonly taken: readonly Taken[] }
function countTaken(one: Taken): number { return one.taken.map(countTaken).length; }
export function takenOut(): number {
  const taken: Taken[] = [];
  const one: Taken = { taken };
  taken.push(one);
  const [copy] = [one].filter((each: Taken): boolean => each === one);
  return copy === undefined ? 0 : countTaken(copy); // CP200: another way to the same value
}

class Itself {
  public readonly itself: Itself | undefined;
  public constructor() { this.itself = this; }
}
function walkItself(one: Itself | undefined): number { return one === undefined ? 0 : walkItself(one.itself); }
export function holdsThis(): number {
  return walkItself(new Itself()); // CP200: this before the end of the construction
}

class Field {
  public readonly field: Field = this;
}
function walkField(one: Field | undefined): number { return one === undefined ? 0 : walkField(one.field); }
export function holdsThisInAField(): number {
  return walkField(new Field()); // CP200: this in the value of a field
}

function same(one: Given): Given { return one; }
class Given {
  public readonly given: Given | undefined;
  public constructor() { this.given = same(this); }
}
function walkGiven(one: Given | undefined): number { return one === undefined ? 0 : walkGiven(one.given); }
export function givesThisAway(): number {
  return walkGiven(new Given()); // CP200: this comes back from a function
}

interface Usual { readonly usual: readonly Usual[] }
function countUsual(one: Usual): number { return one.usual.map(countUsual).length; }
const usual: Usual[] = [];
const ring: Usual = { usual };
usual.push(ring);
function startAt(one: Usual = ring): number { return countUsual(one); } // CP200: the value without an argument
export function withoutAnArgument(): number { return startAt(); }

interface Spread { readonly spread: readonly Spread[] }
function countSpread(one: Spread): number { return one.spread.map(countSpread).length; }
export function spreadArgument(): number {
  const spread: Spread[] = [];
  const one: Spread = { spread };
  spread.push(one);
  const all: [Spread] = [one];
  return countSpread(...all); // CP200: nothing says which argument the parameter gets
}
