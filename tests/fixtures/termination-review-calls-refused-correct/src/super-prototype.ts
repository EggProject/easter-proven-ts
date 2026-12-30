class Base { size(): number { return 1; } }
class Child extends Base { override size(): number { return super.size(); } }
Object.setPrototypeOf(Child.prototype, { size(): number { return 2; } });
function step(): number { return new Child().size(); }
export function run(): number { return step(); }
