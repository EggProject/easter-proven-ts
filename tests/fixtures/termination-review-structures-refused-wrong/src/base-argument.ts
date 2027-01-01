class Base { public constructor(public readonly partsOf31: Base[]) { } }
class Link extends Base { }
function count(link: Base): number { let sum = 0; for (const child of link.partsOf31) { sum = count(child); } return sum; }
export function run(): number { const partsOf31: Base[] = []; const first = new Link(partsOf31); partsOf31.push(first); return count(first); }
