import type { CreatePaymentResponse, PayerDetails } from './types';

export class GatewayError extends Error {
  public readonly code: string;
  public readonly reference?: string;

  constructor(message: string, code: string, reference?: string) {
    super(message);
    this.name = 'GatewayError';
    this.code = code;
    this.reference = reference;
  }
}

export class AuthenticationError extends GatewayError {
  constructor(message: string, reference?: string) {
    super(message, 'invalid_api_key', reference);
    this.name = 'AuthenticationError';
  }
}

export class IdempotencyError extends GatewayError {
  constructor(message: string, reference?: string) {
    super(message, 'idempotency_key_mismatch', reference);
    this.name = 'IdempotencyError';
  }
}

export class APIConnectionError extends GatewayError {
  constructor(message: string) {
    super(message, 'api_connection_error');
    this.name = 'APIConnectionError';
  }
}

export class ValidationError extends GatewayError {
  constructor(message: string, code: string = 'validation_failed', reference?: string) {
    super(message, code, reference);
    this.name = 'ValidationError';
  }
}

/** The payment was created but the provider declined it (HTTP 422, status FAILED). */
export class PaymentFailedError extends GatewayError {
  public readonly payment: CreatePaymentResponse;

  constructor(payment: CreatePaymentResponse) {
    super(payment.reason || 'The payment failed', payment.code || 'payment_failed');
    this.name = 'PaymentFailedError';
    this.payment = payment;
  }
}

/** The law asks who pays and nothing was charged. Ask the payer for `missing`, and pay again with it as `payer` and a new key. */
export class PayerDetailsRequiredError extends GatewayError {
  public readonly missing: (keyof PayerDetails | 'payerPhone')[];

  constructor(message: string, missing: (keyof PayerDetails | 'payerPhone')[], reference?: string) {
    super(message, 'payer_details_required', reference);
    this.name = 'PayerDetailsRequiredError';
    this.missing = missing;
  }
}
