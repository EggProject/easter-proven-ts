// A conversion runs code of the project behind the type of a text or a number: an
// assertion, any or a field hides the object. No name of the loop shows that this code
// makes the list longer, and the emitted code stops the loop.

const listByAssertion: number[] = [1];
const loudByAssertion = {
  toString(): string {
    listByAssertion.push(1);
    return "a";
  },
  valueOf(): number {
    listByAssertion.push(1);
    return 0;
  },
};
export function readByAssertion(): string {
  const name = loudByAssertion as unknown as string;
  let last = "";
  for (const value of listByAssertion) {
    last = `${name}${value}`;
  }
  return last;
}

const listByConstant: number[] = [1];
const loudByConstant = {
  toString(): string {
    listByConstant.push(1);
    return "a";
  },
  valueOf(): number {
    listByConstant.push(1);
    return 0;
  },
};
const constantName = loudByConstant as unknown as string;
export function readByConstant(): string {
  let last = "";
  for (const value of listByConstant) {
    last = `${constantName}${value}`;
  }
  return last;
}

const listByField: number[] = [1];
const loudByField = {
  toString(): string {
    listByField.push(1);
    return "a";
  },
  valueOf(): number {
    listByField.push(1);
    return 0;
  },
};
const holder: { name: string } = { name: loudByField as unknown as string };
export function readByField(): string {
  let last = "";
  for (const value of listByField) {
    last = `${holder.name}${value}`;
  }
  return last;
}

const listByAny: number[] = [1];
const loudByAny = {
  toString(): string {
    listByAny.push(1);
    return "a";
  },
  valueOf(): number {
    listByAny.push(1);
    return 0;
  },
};
export function readByAny(): string {
  const hidden: any = loudByAny;
  const name: string = hidden;
  let last = "";
  for (const value of listByAny) {
    last = `${name}${value}`;
  }
  return last;
}

const listByComparison: number[] = [1];
const loudByComparison = {
  toString(): string {
    listByComparison.push(1);
    return "a";
  },
  valueOf(): number {
    listByComparison.push(1);
    return 0;
  },
};
export function readByComparison(): boolean {
  const limit = loudByComparison as unknown as number;
  let last = false;
  for (let index = 0; index < listByComparison.length; index++) {
    last = index < limit;
  }
  return last;
}

const listByMinus: number[] = [1];
const loudByMinus = {
  toString(): string {
    listByMinus.push(1);
    return "a";
  },
  valueOf(): number {
    listByMinus.push(1);
    return 0;
  },
};
export function readByMinus(): number {
  const limit = loudByMinus as unknown as number;
  let last = 0;
  for (let index = 0; index < listByMinus.length; index++) {
    last = -limit;
  }
  return last;
}

const listByNumber: number[] = [1];
const loudByNumber = {
  toString(): string {
    listByNumber.push(1);
    return "a";
  },
  valueOf(): number {
    listByNumber.push(1);
    return 0;
  },
};
export function readByNumber(): number {
  const limit = loudByNumber as unknown as string;
  let last = 0;
  for (let index = 0; index < listByNumber.length; index++) {
    last = Number(limit);
  }
  return last;
}

const listByEquality: number[] = [1];
const loudByEquality = {
  toString(): string {
    listByEquality.push(1);
    return "a";
  },
  valueOf(): number {
    listByEquality.push(1);
    return 0;
  },
};
export function readByEquality(): boolean {
  const limit = loudByEquality as unknown as number;
  let last = false;
  for (let index = 0; index < listByEquality.length; index++) {
    last = limit == 1;
  }
  return last;
}

const listByKey: number[] = [1];
const loudByKey = {
  toString(): string {
    listByKey.push(1);
    return "a";
  },
  valueOf(): number {
    listByKey.push(1);
    return 0;
  },
};
export function readByKey(): number {
  const key = loudByKey as unknown as string;
  const record: Record<string, number> = {};
  let last = 0;
  for (let index = 0; index < listByKey.length; index++) {
    last = record[key] ?? 0;
  }
  return last;
}

const listByPublicField: number[] = [1];
const loudByPublicField = {
  toString(): string {
    listByPublicField.push(1);
    return "a";
  },
  valueOf(): number {
    listByPublicField.push(1);
    return 0;
  },
};
class ReaderByPublicField {
  public name: string = "a";
  public read(from: readonly number[]): string {
    let last = "";
    for (const value of from) {
      last = `${this.name}${value}`;
    }
    return last;
  }
}
export function readByPublicField(): string {
  const reader = new ReaderByPublicField();
  reader.name = loudByPublicField as unknown as string;
  return reader.read(listByPublicField);
}

const listByPrivateField: number[] = [1];
const loudByPrivateField = {
  toString(): string {
    listByPrivateField.push(1);
    return "a";
  },
  valueOf(): number {
    listByPrivateField.push(1);
    return 0;
  },
};
class ReaderByPrivateField {
  private name: string = "a";
  public hide(): void {
    this.name = loudByPrivateField as unknown as string;
  }
  public read(from: readonly number[]): string {
    let last = "";
    for (const value of from) {
      last = `${this.name}${value}`;
    }
    return last;
  }
}
export function readByPrivateField(): string {
  const reader = new ReaderByPrivateField();
  reader.hide();
  return reader.read(listByPrivateField);
}

const listByVariable: number[] = [1];
const loudByVariable = {
  toString(): string {
    listByVariable.push(1);
    return "a";
  },
  valueOf(): number {
    listByVariable.push(1);
    return 0;
  },
};
let variableName: string = "a";
function hideInVariable(): void {
  variableName = loudByVariable as unknown as string;
}
function readVariable(from: readonly number[]): string {
  let last = "";
  for (const value of from) {
    last = `${variableName}${value}`;
  }
  return last;
}
export function readByVariable(): string {
  hideInVariable();
  return readVariable(listByVariable);
}

const listByPattern: number[] = [1];
const loudByPattern = {
  toString(): string {
    listByPattern.push(1);
    return "a";
  },
  valueOf(): number {
    listByPattern.push(1);
    return 0;
  },
};
function readPattern(
  from: readonly number[],
  { name }: { readonly name: string },
): string {
  let last = "";
  for (const value of from) {
    last = `${name}${value}`;
  }
  return last;
}
export function readByPattern(): string {
  return readPattern(listByPattern, {
    name: loudByPattern as unknown as string,
  });
}

const listByCaughtError: number[] = [1];
const loudByCaughtError = {
  toString(): string {
    listByCaughtError.push(1);
    return "a";
  },
  valueOf(): number {
    listByCaughtError.push(1);
    return 0;
  },
};
export function readByCaughtError(): string {
  let last = "";
  try {
    throw Object.assign(new Error("x"), {
      message: loudByCaughtError as unknown as string,
    });
  } catch (error) {
    if (error instanceof Error) {
      for (const value of listByCaughtError) {
        last = `${error.message}${value}`;
      }
    }
  }
  return last;
}

const setBySet = new Set<number>([1]);
const loudBySet = {
  toString(): string {
    setBySet.add(setBySet.size + 1);
    return "a";
  },
};
export function readBySet(): string {
  const name = loudBySet as unknown as string;
  let last = "";
  for (const value of setBySet) {
    last = `${name}${value}`;
  }
  return last;
}

const listByParameter: number[] = [1];
const loudByParameter = {
  toString(): string {
    listByParameter.push(1);
    return "";
  },
};
function describe(from: readonly number[], name: string): string {
  let text = "";
  for (const value of from) {
    text = `${name}${value}`;
  }
  return text;
}
function describeByIndex(from: readonly number[], name: string): string {
  let text = "";
  for (let index = 0; index < from.length; index++) {
    text = `${name}${index}`;
  }
  return text;
}
export function describeByParameter(): string {
  return describe(listByParameter, loudByParameter as unknown as string);
}
export function describeIndexByParameter(): string {
  return describeByIndex(listByParameter, loudByParameter as unknown as string);
}
