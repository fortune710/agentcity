/** A server's reply that was not a success. */
export class ApiError extends Error {
  constructor(readonly status: number) {
    super(`request failed with status ${String(status)}`);
    this.name = "ApiError";
  }
}
