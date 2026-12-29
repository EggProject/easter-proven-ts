function stop(): void { return; }
class Item { public constructor(private readonly step: () => void) { step(); } }
export function run(): void { void new Item(stop); }
