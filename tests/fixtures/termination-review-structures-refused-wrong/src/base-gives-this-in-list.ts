const made: object[] = [];
class Base { public constructor() { made.push(this); } }
class Link extends Base { public childrenOf33: Link[]; public constructor() { super(); this.childrenOf33 = made as Link[]; } }
function count(link: Link): number { let sum = 0; for (const child of link.childrenOf33) { sum = count(child); } return sum; }
export function run(): number { return count(new Link()); }
