export class Failure extends Error { public constructor(message: string) { super(message); this.name = "Failure"; Object.setPrototypeOf(this, new.target.prototype); } }
export function run(): string { return new Failure("a").message; }
