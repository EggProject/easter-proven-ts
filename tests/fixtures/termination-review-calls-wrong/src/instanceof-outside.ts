export class Kind { other: Kind | undefined; [Symbol.hasInstance](value: unknown): boolean { return this.other !== undefined && value instanceof (this.other as unknown as new () => object); } }
