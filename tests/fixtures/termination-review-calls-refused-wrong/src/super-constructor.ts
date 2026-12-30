class Base { }
class Child extends Base { }
class Other { constructor() { void step(); } }
Object.setPrototypeOf(Child, Other);
function step(): number { void new Child(); return 1; }
export function run(): number { return step(); }
