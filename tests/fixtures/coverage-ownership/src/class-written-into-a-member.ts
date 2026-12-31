interface Counted {
  readonly count: number;
}
let shared: { count: number } = { count: 1 };
class Raising {
  readonly raised: number = (shared.count += 4);
}
class Replaced {}
class Kept {}
const replaced = { Replaced };
const others = { Kept };
const kept = { Kept };
const hidden: { readonly name: string } = Raising;

function define(key: string): void {
  Object.defineProperty(replaced, key, { value: hidden });
}
function defineElsewhere(key: string): void {
  Object.defineProperty(others, key, { value: hidden });
}
define("Replaced");
defineElsewhere("Kept");

function changeWhileReplaced(counted: Counted): number {
  const before = counted.count;
  new replaced.Replaced();
  return counted.count - before;
}
function changeWhileKept(counted: Counted): number {
  const before = counted.count;
  new kept.Kept();
  return counted.count - before;
}

export function definedWrong(): number {
  return changeWhileReplaced(shared);
}
export function definedElsewhere(): number {
  return changeWhileKept(shared);
}
