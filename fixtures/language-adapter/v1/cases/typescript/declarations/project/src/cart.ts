export function addItem(cart: Cart, item: string): Cart {
  return cart;
}

function normalize(item: string): string;
function normalize(item: number): string;
function normalize(item: string | number): string {
  return String(item).trim();
}

export async function* stream() {}

export class Cart {
  items: string[] = [];
  #secret = 1;
  private hidden = 2;
  static empty = () => new Cart();
  handle = (item: string) => this.items.push(item);

  constructor() {}

  total(): number {
    return this.items.length;
  }

  get size(): number {
    return this.items.length;
  }
}

export interface Shopper {
  fill(cart: Cart): void;
}
export type Item = string;
export enum Status {
  Open,
  Closed,
}
export const enum Mode {
  Fast,
}
const MAX = 50;
let counter = 0;
export const Button = () => null;
export const format = function (value: string) {
  return value;
};
export const first = 1,
  second = 2;
export const routes = {
  home: "/",
  getCart: () => null,
  save(cart: Cart) {
    return cart;
  },
};
export const appRouter = router({
  getOrder: procedure.query(() => 1),
});
const internal = { limit: MAX };
export { internal as publicInternal };
const { a, b } = { a: 1, b: 2 };
export namespace Legacy {
  export const version = 1;
}

@injectable()
export class Service {
  @inject() private store = 1;
}

declare function router(routes: object): object;
declare const procedure: { query(handler: () => number): unknown };
declare function injectable(): ClassDecorator;
declare function inject(): PropertyDecorator;
