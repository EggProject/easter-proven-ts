class Base { public static last: Link | null = null; public constructor() { Base.last = this as object as Link; } }
class Link extends Base { public nextOf34: Link | null; public constructor() { super(); this.nextOf34 = Base.last; } }
function count(link: Link | null): number { return link === null ? 0 : count(link.nextOf34); }
export function run(): number { return count(new Link()); }
