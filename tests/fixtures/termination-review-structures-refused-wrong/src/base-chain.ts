class Base { public constructor(public readonly partsOf32: Base[]) { } }
class Middle extends Base { }
class Link extends Middle { }
function count(link: Base): number { let sum = 1; for (const child of link.partsOf32) { sum = count(child) + 1; } return sum; }
export function run(): number { const partsOf32: Base[] = []; const first = new Link(partsOf32); partsOf32.push(first); return count(first); }
