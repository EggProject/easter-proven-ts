class Holder { public constructor(given: object) { return given; } }
class Link extends Holder { public nextOf35: Link | null; public constructor(given: object, nextOf35: Link | null) { super(given); this.nextOf35 = nextOf35; } }
function count(link: Link | null): number { return link === null ? 0 : count(link.nextOf35); }
export function run(): number { const first = new Link({}, null); new Link(first, first); return count(first); }
