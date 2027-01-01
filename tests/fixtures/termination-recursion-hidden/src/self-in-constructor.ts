import type { PositiveOrZeroNumber } from "@easter-proven-ts/types";

class Link { readonly next: Link; constructor() { this.next = this; } }
function walk(link: Link | undefined): PositiveOrZeroNumber { return link === undefined ? 0 : walk(link.next); }
export function f(): PositiveOrZeroNumber { return walk(new Link()); }
