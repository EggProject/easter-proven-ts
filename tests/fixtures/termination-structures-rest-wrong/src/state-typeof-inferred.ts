class Holder { value = null as number | null; again(): number { if (typeof this.value === "number") { this.value = null; return this.again(); } this.value = 1; return this.again(); } }
export function f(): number { return new Holder().again(); }
