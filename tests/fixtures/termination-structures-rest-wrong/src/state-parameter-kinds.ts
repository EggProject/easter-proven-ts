function turn(value: string | number | undefined): number { if (typeof value === "string") { return turn(1); } if (typeof value === "number") { return turn(undefined); } return turn("a"); }
export function f(): number { return turn("a"); }
