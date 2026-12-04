import React, { act } from "react";
import { createRoot } from "react-dom/client";
import EmailReader from "./EmailReader";
import { ToastProvider } from "../ui/Toast";
import { emailService } from "../services/api";

// The reader as a page mounts it: it fetches the mail, and its remote picture
// must be absent from the DOM unless the server says the person chose to see
// that sender's images (remoteImagesAllowed), or they asked for this mail.

jest.mock("../services/api", () => {
  const actual = jest.requireActual("../services/api");
  return {
    ...actual,
    emailService: { ...actual.emailService, getEmail: jest.fn() },
    labelService: { ...actual.labelService, list: jest.fn(() => Promise.resolve({ data: [] })) },
  };
});

globalThis.IS_REACT_ACT_ENVIRONMENT = true;

const mail = {
  id: "m1",
  messageId: "m1",
  from: "Boutique <news@boutique.fr>",
  senderLabel: "Boutique",
  subject: "Les soldes",
  snippet: "Les soldes",
  labelIds: ["INBOX"],
  receivedDate: "2026-12-01T10:00:00Z",
};
const body = '<p>Les soldes</p><img src="https://t.example/pixel.gif" alt="banniere">';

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

const open = async (remoteImagesAllowed) => {
  emailService.getEmail.mockResolvedValue({
    data: { ...mail, body: "Les soldes", bodyHtml: body, remoteImagesAllowed },
  });
  await act(async () => {
    root.render(
      <ToastProvider>
        <EmailReader email={mail} onClose={() => {}} />
      </ToastProvider>,
    );
  });
  await act(async () => {});
};

const remoteImg = () => container.querySelector('img[src*="t.example"]');

test("without a choice for the sender, the remote picture is not in the page", async () => {
  await open(false);
  expect(container.textContent).toContain("Images distantes masquées");
  expect(remoteImg()).toBeNull();
});

test("when the server says the sender is trusted, the picture is in the page", async () => {
  await open(true);
  expect(remoteImg()).not.toBeNull();
  expect(container.textContent).not.toContain("Images distantes masquées");
});

test("\"Afficher les images\" shows it for this mail", async () => {
  await open(false);
  const button = Array.from(container.querySelectorAll("button")).find(
    (b) => b.textContent === "Afficher les images",
  );
  await act(async () => {
    button.click();
  });
  expect(remoteImg()).not.toBeNull();
});
