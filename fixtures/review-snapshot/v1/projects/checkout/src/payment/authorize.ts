// @implements req.payment.5e6f7a8b9c0d
export function authorizeCard(expires: Date, now: Date): boolean {
  return expires.getTime() > now.getTime();
}
