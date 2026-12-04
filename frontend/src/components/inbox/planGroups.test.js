import { groupSuggestions, planTotals, isSure, SURE_CONFIDENCE } from "./planGroups";

// The AI's triage plan: one row per sender and verdict, a "keep" is not a
// task, and only groups sure in every one of their verdicts are tidied in bulk.

const s = (over) => ({
  id: over.id,
  emailId: `e-${over.id}`,
  action: "archive",
  confidence: 0.9,
  senderAddress: "news@boutique.fr",
  senderLabel: "Boutique",
  ...over,
});

test("one row per sender and verdict", () => {
  const { moves } = groupSuggestions([
    s({ id: "1" }),
    s({ id: "2" }),
    s({ id: "3", action: "delete" }),
    s({ id: "4", senderAddress: "lettre@journal.fr", senderLabel: "Journal" }),
  ]);
  expect(moves).toHaveLength(3);
  const boutiqueArchive = moves.find((g) => g.address === "news@boutique.fr" && g.action === "archive");
  expect(boutiqueArchive.items).toHaveLength(2);
});

test("a keep verdict is not a task", () => {
  const plan = groupSuggestions([s({ id: "1", action: "keep" }), s({ id: "2" })]);
  expect(plan.keeps).toHaveLength(1);
  expect(plan.moves).toHaveLength(1);
  expect(planTotals(plan).toTidy).toBe(1);
});

test("a group is sure only when every one of its verdicts reaches the threshold", () => {
  expect(SURE_CONFIDENCE).toBe(0.8);
  expect(isSure(0.8)).toBe(true);
  expect(isSure(0.79)).toBe(false);
  const { moves } = groupSuggestions([s({ id: "1", confidence: 0.95 }), s({ id: "2", confidence: 0.6 })]);
  expect(moves[0].sure).toBe(false);
  expect(planTotals({ moves, keeps: [] }).sure).toBe(0);
});

test("held groups are counted apart", () => {
  const plan = groupSuggestions([s({ id: "1" }), s({ id: "2", senderAddress: "lettre@journal.fr" })]);
  const totals = planTotals(plan, (g) => g.address !== "lettre@journal.fr");
  expect(totals.toTidy).toBe(1);
  expect(totals.held).toBe(1);
});
