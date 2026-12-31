interface Counted {
  readonly count: number;
}
let shared: { count: number } = { count: 1 };
class Raising {
  readonly raised: number = (shared.count += 4);
}
class Replaced {}
class Kept {}
class Other {}
const replaced = { Replaced };
const others = { Other };
const kept = { Kept };
const intoReplaced: Record<string, object> = replaced;
const intoOthers: Record<string, object> = others;
const hidden: { readonly name: string } = Raising;

function write(key: string): void {
  intoReplaced[key] = hidden;
}
function writeElsewhere(key: string): void {
  intoOthers[key] = hidden;
}
write("Replaced");
writeElsewhere("Kept");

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

export function writtenWrong(): number {
  return changeWhileReplaced(shared);
}
export function writtenElsewhere(): number {
  return changeWhileKept(shared);
}
