export abstract class Worker { public abstract go(): void; public run(): void { this.go(); } }
class One extends Worker { public go(): void { this.run(); } }
export function show(): void { new One().run(); }
