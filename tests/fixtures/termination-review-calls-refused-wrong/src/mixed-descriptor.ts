const own: { size: number } = { get size(): number { return show(); } };
export function show(): number { return (Object.getOwnPropertyDescriptor(own, "size")?.get as (() => number) | undefined)?.() ?? 0; }
