// The streak counts days in the person's own time zone. These tests run in
// Europe/Paris (jest.globalSetup.js), where a day boundary sits away from UTC.
import { dayKey, recordTriage, getStreakState } from "./streak";

beforeEach(() => {
  localStorage.clear();
  jest.useFakeTimers();
});
afterEach(() => jest.useRealTimers());

const at = (iso) => jest.setSystemTime(new Date(iso));

test("half past midnight in Paris is already the next day", () => {
  // 23:30 UTC on 1 December is 00:30 on 2 December in Paris.
  expect(dayKey(new Date("2026-12-01T23:30:00Z"))).toBe("2026-12-02");
  expect(dayKey(new Date("2026-12-01T22:59:00Z"))).toBe("2026-12-01");
});

test("sorting just after midnight starts the new day and keeps the streak", () => {
  at("2026-12-01T19:00:00Z"); // 20:00 in Paris, 1 December
  recordTriage(5);
  at("2026-12-01T23:30:00Z"); // 00:30 in Paris, 2 December
  const state = recordTriage(3);
  expect(state.today).toBe(3);
  expect(state.streak).toBe(2);
});

test("a day without sorting breaks the streak", () => {
  at("2026-12-01T10:00:00Z");
  recordTriage(1);
  at("2026-12-03T10:00:00Z");
  expect(getStreakState().streak).toBe(0);
});
