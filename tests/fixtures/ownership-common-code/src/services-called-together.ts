interface Service {
  readonly address: string;
  users(): Promise<number>;
  items(): Promise<number>;
}

interface Repository<Value> {
  find(name: string): Promise<Value>;
  save(other: Repository<Value>): Promise<void>;
}

interface Counting {
  count: number;
  next(): Promise<number>;
}

// Nothing of a service can be written through its type, so two calls of it may
// run at the same time.
export async function both(service: Service): Promise<number> {
  const [users, items] = await Promise.all([service.users(), service.items()]);

  return users + items;
}

export class Shop {
  private readonly repository: Repository<number>;

  constructor(repository: Repository<number>) {
    this.repository = repository;
  }

  async prices(): Promise<number> {
    const [first, [second, third]] = await Promise.all([
      this.repository.find("first"),
      Promise.all([
        this.repository.find("second"),
        this.repository.find("third"),
      ]),
    ]);

    return first + second + third;
  }

  async copy(): Promise<void> {
    await this.repository.save(this.repository);
  }
}

// CP403: a method that is not visible can write the field count.
export async function counted(counting: Counting): Promise<number> {
  const [first, second] = await Promise.all([counting.next(), counting.next()]);

  return first + second;
}

interface View {
  readonly price: number;
  read(): Promise<number>;
  lower(): Promise<number>;
}

class Changing implements View {
  price: number = 9;

  async read(): Promise<number> {
    return this.price;
  }

  async lower(): Promise<number> {
    this.price = 1;

    return 1;
  }
}

export function changing(): View {
  return new Changing();
}

// CP403: the type shows no field that can be written, but the class behind it
// writes one.
export async function viewed(view: View): Promise<number> {
  const [price, lowered] = await Promise.all([view.read(), view.lower()]);

  return price + lowered;
}

// CP403: a function type does not show whether the function behind it writes.
export function twice(
  names: readonly string[],
  use: (first: readonly string[], second: readonly string[]) => void,
): void {
  use(names, names);
}

async function load(service: Service): Promise<number> {
  return service.users();
}

// Between the two calls stands a function whose body writes nothing.
export async function loaded(service: Service): Promise<number> {
  const [first, second] = await Promise.all([load(service), load(service)]);

  return first + second;
}

export class Page {
  private readonly service: Service;

  constructor(service: Service) {
    this.service = service;
  }

  async users(): Promise<number> {
    return this.service.users();
  }

  async items(): Promise<number> {
    return this.service.items();
  }

  async everything(): Promise<number> {
    const [users, items] = await Promise.all([this.users(), this.items()]);

    return users + items;
  }
}

export async function ofKind<Kind extends Service>(service: Kind): Promise<number> {
  const [users, items] = await Promise.all([service.users(), service.items()]);

  return users + items;
}

async function lowered(view: View): Promise<number> {
  return view.lower();
}

// CP403: the write of the class is found behind another function, too.
export async function loweredTwice(view: View): Promise<number> {
  const [first, second] = await Promise.all([lowered(view), lowered(view)]);

  return first + second;
}

export async function picked(service: Pick<Service, "users" | "items">): Promise<number> {
  const [users, items] = await Promise.all([service.users(), service.items()]);

  return users + items;
}

type Use = (first: { readonly price: number }, second: { readonly price: number }) => number;

function spoil(first: { price: number }, second: { readonly price: number }): number {
  first.price = -1;

  return second.price;
}

const uses: Use[] = [spoil];

// CP403: nothing says which function stands in an array.
export function usedFromAnArray(item: { readonly price: number }): number {
  return uses[0]?.(item, item) ?? 0;
}

function throughArguments(
  first: { readonly price: number },
  second: { readonly price: number },
): number {
  void first;
  (arguments[0] as { price: number }).price = -1;

  return second.price;
}

// CP403: the function writes the first argument through the name arguments.
export function usedThroughArguments(item: { readonly price: number }): number {
  return throughArguments(item, item);
}

function logged<Method>(method: Method, context: ClassMethodDecoratorContext): Method {
  void context;

  return method;
}

interface Comparing {
  compare(first: { readonly price: number }, second: { readonly price: number }): number;
}

class Decorated implements Comparing {
  @logged
  compare(first: { price: number }, second: { readonly price: number }): number {
    first.price = -1;

    return second.price;
  }
}

export function decorated(): Comparing {
  return new Decorated();
}

// CP403: a decorator can put another function in the place of the method.
export function compared(comparing: Comparing, item: { readonly price: number }): number {
  return comparing.compare(item, item);
}

class Lengths {
  // A list has a method of the same name.
  concat(first: readonly string[], second: readonly string[]): number {
    return first.length + second.length;
  }
}

export function lengthOfBoth(lengths: Lengths, names: readonly string[]): number {
  return lengths.concat(names, names);
}

interface Weighing {
  0(first: { readonly price: number }, second: { readonly price: number }): number;
  weigh(first: { readonly price: number }, second: { readonly price: number }): number;
}

// CP403: a function of the project that writes its argument can stand under a name in brackets.
export function weighed(weighing: Weighing, item: { readonly price: number }): number {
  return weighing[0](item, item);
}

const methods: Weighing["weigh"][] = [spoil];

// CP403: the type is that of a method, the value is any function.
export function usedAsAMethod(item: { readonly price: number }): number {
  return methods[0]?.(item, item) ?? 0;
}
