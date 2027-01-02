import React, { act } from "react";
import { createRoot } from "react-dom/client";
import { MemoryRouter } from "react-router-dom";
import { ThemeProvider } from "../theme";
import { HotelThemeProvider, useHotel, useRiviera } from "./HotelTheme";
import Riviera from "./Riviera";
import RivieraHall from "../../components/landing/RivieraHall";

jest.mock("../../contexts/InstanceContext", () => ({
  useInstance: () => ({ uiTheme: "hotel", selfHosted: true }),
}));

globalThis.IS_REACT_ACT_ENVIRONMENT = true;

let host;
let root;

beforeEach(() => {
  host = document.createElement("div");
  document.body.appendChild(host);
  root = createRoot(host);
});
afterEach(() => {
  act(() => root.unmount());
  host.remove();
  sessionStorage.clear();
  localStorage.clear();
});

function Probe() {
  const hotel = useHotel();
  const riviera = useRiviera();
  return <span>{riviera ? "riviera" : hotel ? "hotel" : "classic"}</span>;
}

test("a Riviera preview reaches the dashboard, then releases the body and returns to the server theme", async () => {
  const draw = async (location) => {
    await act(async () => {
      root.render(
        <MemoryRouter key={location} initialEntries={[location]}>
          <HotelThemeProvider>
            <Probe />
          </HotelThemeProvider>
        </MemoryRouter>,
      );
    });
  };
  await draw("/inbox?ui=riviera");
  expect(host.textContent).toBe("riviera");
  expect(document.body.classList.contains("theme-riviera")).toBe(true);
  expect(document.body.classList.contains("ht-app")).toBe(true);
  await draw("/");
  expect(host.textContent).toBe("riviera");
  expect(document.body.classList.contains("ht-app")).toBe(false);
  await draw("/?ui=default");
  expect(host.textContent).toBe("hotel");
  expect(document.body.classList.contains("theme-riviera")).toBe(false);
  await draw("/?ui=classic");
  expect(host.textContent).toBe("classic");
  expect(document.body.classList.contains("theme-hotel")).toBe(false);
  expect(document.documentElement.classList.contains("rv-html")).toBe(false);
});

test("both posters own their SVG resources, even when both are at night", () => {
  act(() =>
    root.render(
      <>
        <Riviera night />
        <Riviera night />
      </>,
    ),
  );
  const ids = [...host.querySelectorAll("[id]")].map((node) => node.id);
  expect(ids.length).toBeGreaterThan(0);
  expect(new Set(ids).size).toBe(ids.length);
  for (const svg of host.querySelectorAll("svg")) {
    const local = [...svg.querySelectorAll("[id]")].map((node) => node.id);
    for (const ref of svg.querySelectorAll(
      "[clip-path], [fill^='url'], [href]",
    )) {
      const url =
        ref.getAttribute("clip-path") ||
        ref.getAttribute("href") ||
        ref.getAttribute("fill");
      expect(local).toContain(url.match(/#([^)]+)/)[1]);
    }
  }
});

test("on a self-hosted instance without Google, offer one registration form and no monthly quota", () => {
  const start = jest.fn();
  const auth = { mode: "register", email: "", password: "" };
  act(() =>
    root.render(
      <MemoryRouter>
        <ThemeProvider>
          <RivieraHall
            count={4212}
            auth={auth}
            isConfigured={false}
            onStart={start}
          />
        </ThemeProvider>
      </MemoryRouter>,
    ),
  );
  expect(host.querySelectorAll("#auth-card")).toHaveLength(1);
  expect(host.querySelector("#auth-email").type).toBe("email");
  expect(host.querySelector("#auth-password").minLength).toBe(8);
  expect(host.textContent).not.toContain("par mois");
  expect(host.textContent).not.toContain("Continuer avec Google");
  act(() => host.querySelector(".rv-start").click());
  expect(start).toHaveBeenCalledTimes(1);
});
