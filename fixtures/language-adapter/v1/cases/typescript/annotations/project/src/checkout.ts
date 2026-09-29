// @implements req.checkout.1a2b3c4d5e6f Line comment
export function place() {}

/* @implements req.checkout.2b3c4d5e6f7a */
export class Order {}

/**
 * Submits an order.
 *
 * @implements req.checkout.3c4d5e6f7a8b.1 Validate the basket
 * @implements req.checkout.3c4d5e6f7a8b.2 Reserve the stock
 */
export function submit() {
  const total = 1; // @implements req.checkout.4d5e6f7a8b9c Inside a body
  return total;
}

const single = '// @implements req.checkout.5e6f7a8b9c0d in a string';
const double = "/* @implements req.checkout.6f7a8b9c0d1e */";
const template = `
// @implements req.checkout.7a8b9c0d1e2f in a template
`;
const pattern = /"/; // @implements req.checkout.8b9c0d1e2f3a After a regular expression
export const quoted = 1;

// @implements req.checkout.9c0d1e2f3a4b First @verifies scn.checkout.0d1e2f3a4b5c.unit Second
export function both() {}

/** @implements req.checkout.1e2f3a4b5c6d Overloads */
export function parse(value: string): number;
export function parse(value: number): number;
export function parse(value: string | number): number {
  return Number(value);
}

// @implements req.checkout.2f3a4b5c6d7e Decorated
@sealed
export class Sealed {}

export class Basket {
  // @implements req.checkout.3a4b5c6d7e8f A method
  add() {}
}

// @implements req.checkout.4b5c6d7e8f9a Seven blank lines are too many







export function tooFar() {}

declare function sealed(target: object): void;

const greeting = "héllo 👋"; // @implements req.checkout.5c6d7e8f9a0b After multi-byte text
export function greet() {}
