interface Counted {
  readonly count: number;
}
let shared: { count: number } = { count: 1 };
class Raising {
  readonly raised: number = (shared.count += 4);
}
class Inheriting extends Raising {}
const Constant = class {
  readonly raised: number = (shared.count += 4);
};
class Plain {
  readonly raised: number = 4;
}
class InheritingPlain extends Plain {}
const ConstantPlain = class {
  readonly raised: number = 4;
};

function changeWhileInherited(counted: Counted): number {
  const before = counted.count;
  new Inheriting();
  return counted.count - before;
}
function changeWhileConstant(counted: Counted): number {
  const before = counted.count;
  new Constant();
  return counted.count - before;
}
function changeWhilePlain(counted: Counted): number {
  const before = counted.count;
  new InheritingPlain();
  new ConstantPlain();
  return counted.count - before;
}

export function inheritedWrong(): number {
  return changeWhileInherited(shared);
}
export function constantWrong(): number {
  return changeWhileConstant(shared);
}
export function plain(): number {
  return changeWhilePlain(shared);
}
