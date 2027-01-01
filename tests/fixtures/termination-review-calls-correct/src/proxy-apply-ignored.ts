const handler: ProxyHandler<() => number> = { apply(target: () => number): number { return target(); } };
export function run(): void { void handler.apply?.((): number => 1, undefined, []); }
