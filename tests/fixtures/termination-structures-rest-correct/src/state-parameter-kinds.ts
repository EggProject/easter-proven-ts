function turn(value: string | number | undefined): number { if (typeof value === "string") { return turn(1); } if (typeof value === "number") { return turn(undefined); } return 0; }
export function f(): number { return turn("a"); }
