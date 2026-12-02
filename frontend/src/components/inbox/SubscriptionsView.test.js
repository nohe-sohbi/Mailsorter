import React, { act } from "react";
import { createRoot } from "react-dom/client";
import SubscriptionsView from "./SubscriptionsView";

// The "Abonnements" tab, drawn from its props: each list offers "Se
// désabonner" and "Se désabonner et archiver", a list already left says so,
// and a sender that does not read offers nothing.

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

const subs = [
  {
    senderEmail: "news@boutique.fr",
    senderName: "Boutique",
    senderEmailShown: "news@boutique.fr",
    sampleMessageId: "m1",
    emailCount: 4,
    oneClick: true,
  },
  {
    senderEmail: "lettre@journal.fr",
    senderName: "Journal",
    senderEmailShown: "lettre@journal.fr",
    sampleMessageId: "m2",
    emailCount: 1,
    unsubscribed: true,
  },
  {
    senderEmail: "",
    senderName: "Expéditeur illisible",
    senderEmailShown: "",
    sampleMessageId: "m3",
    emailCount: 2,
    senderUnreadable: true,
  },
];

const draw = (props) =>
  act(() =>
    root.render(
      <SubscriptionsView
        subscriptions={subs}
        unsubscribing={null}
        onUnsubscribe={() => {}}
        {...props}
      />,
    ),
  );

const buttons = (text) =>
  [...container.querySelectorAll("button")].filter((b) =>
    (b.textContent + (b.getAttribute("aria-label") || "")).includes(text),
  );

test("counts the lists still active", () => {
  draw();
  expect(container.textContent).toContain("2 newsletters");
});

test("unsubscribes, with or without archiving the past mail", () => {
  const onUnsubscribe = jest.fn();
  draw({ onUnsubscribe });
  const plain = buttons("Se désabonner").filter((b) => b.textContent.includes("Se désabonner"));
  expect(plain).toHaveLength(1);
  act(() => plain[0].click());
  expect(onUnsubscribe).toHaveBeenLastCalledWith({ messageId: "m1", key: "news@boutique.fr" });

  const archive = buttons("Se désabonner et archiver tous les emails de news@boutique.fr");
  expect(archive).toHaveLength(1);
  act(() => archive[0].click());
  expect(onUnsubscribe).toHaveBeenLastCalledWith({ messageId: "m1", alsoArchive: true, key: "news@boutique.fr" });
});

test("a list already left says so, and a sender that does not read offers nothing", () => {
  draw();
  expect(container.textContent).toContain("Désabonné");
  expect(buttons("Journal")).toHaveLength(0);
  expect(buttons("Expéditeur illisible")).toHaveLength(0);
});

test("the list being unsubscribed shows it is busy", () => {
  draw({ unsubscribing: "news@boutique.fr" });
  const plain = buttons("Se désabonner").filter((b) => b.textContent.includes("Se désabonner"));
  expect(plain[0].disabled).toBe(true);
});

test("an empty tab says how lists are found", () => {
  draw({ subscriptions: [] });
  expect(container.textContent).toContain("Aucun abonnement détecté");
});
