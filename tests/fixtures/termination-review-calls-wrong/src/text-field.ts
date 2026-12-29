const holder: { name: string } = { name: Object.fromEntries([["toString", (): string => show()]]) as unknown as string };
export function show(): string { return `${holder.name}`; }
