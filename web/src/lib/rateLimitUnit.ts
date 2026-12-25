// Rate-limit form unit logic, kept out of the component so it can be unit tested.

export interface RateFields {
  requests_per_second: number;
  requests_per_minute?: number;
}

/** Starting unit for a new policy or an existing one. */
export function startingUnit(r?: Partial<RateFields>): boolean {
  return !!r?.requests_per_minute;
}

/** The rate typed into the field for the chosen unit. */
export function shownRate(f: RateFields, perMinute: boolean): number {
  return perMinute ? f.requests_per_minute ?? 0 : f.requests_per_second;
}

/** Apply a typed value or a unit change, keeping the chosen unit explicit. */
export function applyRate<T extends RateFields>(
  f: T,
  perMinute: boolean,
  value: number,
  minute = perMinute,
): { fields: T; perMinute: boolean } {
  return {
    perMinute: minute,
    fields: minute
      ? { ...f, requests_per_minute: value, requests_per_second: 0 }
      : { ...f, requests_per_second: value, requests_per_minute: 0 },
  };
}
