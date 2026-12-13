import { http } from './http';

/** fetch with the session applied; returns the raw Response. Prefer apiFetch or RTK Query. */
export const fetchAuth = (url: string, options: RequestInit = {}) => http(url, options);
