let kept: Item | undefined;
export function keep(item: Item): void { kept = item; }
export class Item { public constructor(public readonly action: () => number = again) {} }
export function again(): number { return kept === undefined ? 0 : kept.action(); }
