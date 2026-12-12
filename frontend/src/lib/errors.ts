import { ApiError } from './apiError';

/** Extracts a readable message and support reference from any error shape (ApiError, RTK Query, Error). */
export function describeError(error: unknown): { message: string; reference?: string } {
  if (error instanceof ApiError) return { message: error.message, reference: error.reference };
  if (error && typeof error === 'object') {
    const e = error as { data?: { message?: string; error?: string; reference?: string }; error?: string; message?: string };
    const message = e.data?.message || e.data?.error || e.error || e.message;
    if (message) return { message, reference: e.data?.reference };
  }
  return { message: 'Something went wrong. Please try again.' };
}
