class Path { public toString(): string { return this == ("a" as unknown as null) ? "a" : "b"; } }
export function show(): string { return String(new Path()); }
