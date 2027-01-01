export class Late { other: Late | undefined; then(done: (value: number) => void): void { if (this.other !== undefined) { void wait(this.other); } done(1); } }
export async function wait(late: Late): Promise<void> { await late; }
