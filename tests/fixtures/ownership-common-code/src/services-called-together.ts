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
