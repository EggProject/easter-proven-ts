interface Plain { price: number }
export function counted(total: Plain): number { [1, 2].forEach(function (this: Plain, one: number): void { this.price += one; }, total); return total.price; }
