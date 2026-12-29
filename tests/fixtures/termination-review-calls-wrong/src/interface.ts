interface Shape { area(): number }
export class Twice implements Shape { inner: Shape; constructor(inner: Shape) { this.inner = inner; } area(): number { return this.inner.area() * 2; } }
