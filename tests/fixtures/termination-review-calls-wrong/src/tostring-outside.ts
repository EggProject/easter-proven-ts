export class Path { parent: Path | undefined; toString(): string { return this.parent === undefined ? "" : `${this.parent}/`; } }
