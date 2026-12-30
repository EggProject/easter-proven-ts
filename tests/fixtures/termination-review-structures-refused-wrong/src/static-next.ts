class Link { public static nextOf50: Link | null = null; public nextOf50: Link | null = null; }
function count(link: Link | null): number { return link === null ? 0 : count(link.nextOf50); }
export function run(): number { const first = new Link(); first.nextOf50 = first; return count(first); }
