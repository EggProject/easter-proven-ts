enum Access {
  Read = 1,
  Write = 2,
}
interface Rule {
  access: Access;
}
export function both(): Access {
  return Access.Read | Access.Write;
}
export function compared(value: number): Access {
  if (value === Access.Read || value === Access.Write) {
    return value;
  }
  return Access.Read;
}
export function returnedWrong(value: number): Access {
  return value;
}
export function writtenWrong(rule: Rule, value: number): void {
  rule.access = value;
}
export function computedWrong(access: Access): Access {
  return access + 1;
}
export function nestedWrong(rules: { access: number }[]): Rule[] {
  return rules;
}
