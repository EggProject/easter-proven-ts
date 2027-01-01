class Path { public toString(): string { return (this as unknown as string) == "a" ? "a" : "b"; } }
export function show(): string { return String(new Path()); }
