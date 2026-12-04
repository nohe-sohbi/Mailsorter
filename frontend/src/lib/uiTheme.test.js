import { resolveUiTheme, serverUiTheme } from "./uiTheme";

// Which look renders: ?ui= for this tab first, then what this tab asked
// before, then the server's UI_THEME; anything unknown reads as classic.

test("an unknown server value reads as classic", () => {
  expect(serverUiTheme("hotel")).toBe("hotel");
  expect(serverUiTheme("grand-hotel")).toBe("classic");
  expect(serverUiTheme(undefined)).toBe("classic");
});

test("?ui= wins over what the tab remembered and over the server", () => {
  expect(resolveUiTheme("classic", "?ui=hotel", "classic")).toBe("hotel");
});

test("the remembered preview wins over the server, until ?ui=default", () => {
  expect(resolveUiTheme("classic", "", "hotel")).toBe("hotel");
  expect(resolveUiTheme("classic", "?ui=default", "hotel")).toBe("classic");
});
