const all: { price: number }[] = [{ price: 1 }];
export function table(): void { console.log(all[0]); }
export function collect(groups: Map<string, object[]>, one: object): void { groups.get("a")?.push(one); }
export function start(): number { const groups: Map<string, object[]> = new Map([["a", []]]); collect(groups, {}); return groups.size; }
