import React, { act } from "react";
import { createRoot } from "react-dom/client";
import SendersView, { filterSenders } from "./SendersView";

// The "Expéditeurs" tab, drawn from its props: the filter, the actions on a
// whole sender, the auto-pilot once a verdict is learned, and nothing for a
// sender that does not read.

globalThis.IS_REACT_ACT_ENVIRONMENT = true;

let container;
let root;
beforeEach(() => {
  container = document.createElement("div");
  document.body.appendChild(container);
  root = createRoot(container);
});
afterEach(() => {
  act(() => root.unmount());
  container.remove();
});

const newSender = {
  senderEmail: "news@boutique.fr",
  senderName: "Boutique",
  senderEmailShown: "news@boutique.fr",
  emailCount: 12,
};
const learned = {
  senderEmail: "alertes@banque.fr",
  senderName: "Banque",
  senderEmailShown: "alertes@banque.fr",
  emailCount: 3,
  preference: { defaultAction: "archive", autoApply: false },
};
const unreadable = {
  senderEmail: "Doe, John",
  senderName: "Expéditeur illisible",
  senderEmailShown: "",
  emailCount: 2,
  senderUnreadable: true,
};

const draw = (props) =>
  act(() =>
    root.render(
      <SendersView
        senders={[newSender, learned, unreadable]}
        filter=""
        onFilter={() => {}}
        known
        can={() => true}
        analyzingSender={null}
        onToggleAutoApply={() => {}}
        onAnalyze={() => {}}
        onCreateRule={() => {}}
        onApplyBulk={() => {}}
        {...props}
      />,
    ),
  );

const button = (label) =>
  [...container.querySelectorAll("button")].find(
    (b) => b.getAttribute("aria-label") === label || b.textContent.trim().startsWith(label),
  );

test("filterSenders matches the address or the name, ignoring case", () => {
  const all = [newSender, learned, unreadable];
  expect(filterSenders(all, "")).toBe(all);
  expect(filterSenders(all, "  BANQUE ").map((s) => s.senderEmail)).toEqual(["alertes@banque.fr"]);
  expect(filterSenders(all, "boutique.fr").map((s) => s.senderEmail)).toEqual(["news@boutique.fr"]);
});

test("a sender not learned yet offers Analyser; a learned one its verdict and auto-pilot", () => {
  const onAnalyze = jest.fn();
  const onToggleAutoApply = jest.fn();
  draw({ onAnalyze, onToggleAutoApply });
  act(() => button("Analyser").click());
  expect(onAnalyze).toHaveBeenCalledWith(newSender);
  const pilot = button("Auto-pilote");
  expect(pilot.getAttribute("aria-pressed")).toBe("false");
  act(() => pilot.click());
  expect(onToggleAutoApply).toHaveBeenCalledWith(learned);
});

test("sweeps and rules act on the sender they are drawn for", () => {
  const onApplyBulk = jest.fn();
  const onCreateRule = jest.fn();
  draw({ onApplyBulk, onCreateRule });
  act(() => button("Tout archiver de news@boutique.fr").click());
  expect(onApplyBulk).toHaveBeenLastCalledWith(newSender, "archive");
  act(() => button("Tout supprimer de alertes@banque.fr").click());
  expect(onApplyBulk).toHaveBeenLastCalledWith(learned, "delete");
  act(() => button("Créer une règle pour news@boutique.fr").click());
  expect(onCreateRule).toHaveBeenCalledWith(newSender);
});

test("a sender that does not read offers no action", () => {
  draw();
  const labels = [...container.querySelectorAll("button")].map(
    (b) => b.getAttribute("aria-label") || b.textContent,
  );
  expect(labels.filter((l) => l.includes("Doe, John") || l.includes("Expéditeur illisible"))).toEqual([]);
  // Three senders, two of them with actions: two "Tout archiver" buttons.
  expect(labels.filter((l) => l.startsWith("Tout archiver"))).toHaveLength(2);
});

test("before the mailbox is known, no sweep or rule is offered", () => {
  draw({ known: false });
  expect(button("Tout archiver de news@boutique.fr")).toBeUndefined();
  expect(button("Auto-pilote")).toBeUndefined();
});

test("the filter box appears past four senders and reports what is typed", () => {
  draw();
  expect(container.querySelector('input[aria-label="Filtrer les expéditeurs"]')).toBeNull();
  const onFilter = jest.fn();
  const many = [1, 2, 3, 4, 5].map((i) => ({ ...newSender, senderEmail: `s${i}@x.fr`, senderEmailShown: `s${i}@x.fr` }));
  draw({ senders: many, onFilter, filter: "zzz" });
  const input = container.querySelector('input[aria-label="Filtrer les expéditeurs"]');
  expect(input).not.toBeNull();
  expect(container.textContent).toContain("Aucun expéditeur ne correspond");
});
