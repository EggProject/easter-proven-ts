class Base { public constructor(public readonly parts: readonly Base[]) { } }
class Link extends Base { }
function count(link: Base): number { let sum = 1; for (const child of link.parts) { sum = count(child) + 1; } return sum; }
export function run(): number { return count(new Link([new Link([])])); }
