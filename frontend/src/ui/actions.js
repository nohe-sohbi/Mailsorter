import {
  Archive,
  Trash,
  Tag,
  Pin,
  Mail,
  Undo,
  Clock,
  BellOff,
  Star,
} from "./icons";

// The single source of truth for how a triage action looks and reads.
//
// This vocabulary used to be redefined in five files (Inbox, Rules, History,
// Pricing, Account) with drifting keys and colours: the same "Archivé" badge was
// sky-600 in one screen and sky-700 in another, and Pricing rendered blank chips
// for `read`/`star` because its table simply had no entry for them. One table
// with a real fallback removes both classes of bug.
//
// `quiet` is the tinted button for a verdict the user can apply in one tap (the
// triage plan): coloured like the verb's chip, so a row reads at a glance, and
// never solid, because the solid primary is kept for the one bulk action.
//
// Keys are the canonical backend vocabulary. Synonyms the API also emits
// (`trash`, `markRead`) are folded onto their canonical key by `actionMeta`.
export const ACTIONS = {
  archive: {
    key: "archive",
    label: "Archiver",
    past: "Archivé",
    pastPlural: "Archivés",
    Icon: Archive,
    chip: "bg-info-50 text-info-700",
    solid: "bg-info-fill",
    ring: "rgb(var(--info-500))",
    quiet: "bg-info-50 text-info-700 hover:bg-info-100",
    destructive: false,
  },
  delete: {
    key: "delete",
    label: "Supprimer",
    past: "Supprimé",
    pastPlural: "Supprimés",
    Icon: Trash,
    chip: "bg-danger-50 text-danger-700",
    solid: "bg-danger-fill",
    ring: "rgb(var(--danger-500))",
    quiet: "bg-danger-50 text-danger-700 hover:bg-danger-100",
    destructive: true,
  },
  label: {
    key: "label",
    label: "Étiqueter",
    past: "Étiqueté",
    pastPlural: "Étiquetés",
    Icon: Tag,
    chip: "bg-caution-50 text-caution-700",
    solid: "bg-caution-fill",
    ring: "rgb(var(--caution-500))",
    quiet: "bg-caution-50 text-caution-700 hover:bg-caution-100",
    destructive: false,
  },
  keep: {
    key: "keep",
    label: "Garder",
    past: "Gardé",
    pastPlural: "Gardés",
    Icon: Pin,
    chip: "bg-positive-50 text-positive-700",
    solid: "bg-positive-fill",
    ring: "rgb(var(--positive-500))",
    quiet: "bg-positive-50 text-positive-700 hover:bg-positive-100",
    destructive: false,
  },
  read: {
    key: "read",
    label: "Marquer comme lu",
    past: "Lu",
    pastPlural: "Lus",
    Icon: Mail,
    chip: "bg-ink-100 text-ink-700",
    solid: "bg-ink-500",
    ring: "rgb(var(--ink-400))",
    destructive: false,
  },
  unread: {
    key: "unread",
    label: "Marquer comme non lu",
    past: "Marqué non lu",
    pastPlural: "Marqués non lus",
    Icon: Mail,
    chip: "bg-ink-100 text-ink-700",
    solid: "bg-ink-500",
    ring: "rgb(var(--ink-400))",
    destructive: false,
  },
  star: {
    key: "star",
    label: "Mettre en favori",
    past: "Favori",
    pastPlural: "Favoris",
    Icon: Star,
    chip: "bg-caution-50 text-caution-700",
    solid: "bg-caution-fill",
    ring: "rgb(var(--caution-500))",
    destructive: false,
  },
  unstar: {
    key: "unstar",
    label: "Retirer des favoris",
    past: "Retiré des favoris",
    pastPlural: "Retirés des favoris",
    Icon: Star,
    chip: "bg-ink-100 text-ink-700",
    solid: "bg-ink-500",
    ring: "rgb(var(--ink-400))",
    destructive: false,
  },
  snooze: {
    key: "snooze",
    label: "Reporter",
    past: "Reporté",
    pastPlural: "Reportés",
    Icon: Clock,
    chip: "bg-brand-50 text-brand-700",
    solid: "bg-brand-fill",
    ring: "rgb(var(--brand-500))",
    destructive: false,
  },
  unsubscribe: {
    key: "unsubscribe",
    label: "Se désabonner",
    past: "Désabonné",
    pastPlural: "Désabonnés",
    Icon: BellOff,
    chip: "bg-caution-50 text-caution-700",
    solid: "bg-caution-fill",
    ring: "rgb(var(--caution-500))",
    destructive: false,
  },
  // Reversals, logged by the ledger when the user undoes something.
  unarchive: {
    key: "unarchive",
    label: "Désarchiver",
    past: "Désarchivé",
    pastPlural: "Désarchivés",
    Icon: Undo,
    chip: "bg-positive-50 text-positive-700",
    solid: "bg-positive-fill",
    ring: "rgb(var(--positive-500))",
    destructive: false,
  },
  untrash: {
    key: "untrash",
    label: "Restaurer",
    past: "Restauré",
    pastPlural: "Restaurés",
    Icon: Undo,
    chip: "bg-positive-50 text-positive-700",
    solid: "bg-positive-fill",
    ring: "rgb(var(--positive-500))",
    destructive: false,
  },
  unlabel: {
    key: "unlabel",
    label: "Retirer l'étiquette",
    past: "Étiquette retirée",
    pastPlural: "Étiquettes retirées",
    Icon: Undo,
    chip: "bg-positive-50 text-positive-700",
    solid: "bg-positive-fill",
    ring: "rgb(var(--positive-500))",
    destructive: false,
  },
};

// On a mailbox connected over IMAP a label is a folder: the same verdict files
// the mail there, out of the inbox, so it reads as what it does ("Classer"),
// and taking it back off brings the mail back to the inbox.
const ON_FOLDERS = {
  label: {
    ...ACTIONS.label,
    label: "Classer",
    past: "Classé",
    pastPlural: "Classés",
  },
  unlabel: {
    ...ACTIONS.unlabel,
    label: "Remettre dans la boîte",
    past: "Remis dans la boîte",
    pastPlural: "Remis dans la boîte",
  },
};

// Synonyms emitted by different parts of the API for the same act.
const ALIASES = {
  trash: "delete",
  markRead: "read",
  markUnread: "unread",
};

// A neutral entry so an action key nobody anticipated renders as itself rather
// than as an uncoloured chip with an empty label.
const unknownAction = (raw) => ({
  key: raw || "unknown",
  label: raw || "Action",
  past: raw || "Action",
  Icon: Mail,
  chip: "bg-ink-100 text-ink-700",
  solid: "bg-ink-500",
  ring: "rgb(var(--ink-400))",
  destructive: false,
  unknown: true,
});

export const canonicalAction = (raw) => ALIASES[raw] || raw;

// `folders` is true on a mailbox connected over IMAP (`isImap`), where a label
// is a folder.
export function actionMeta(raw, { folders = false } = {}) {
  const key = canonicalAction(raw);
  return (folders && ON_FOLDERS[key]) || ACTIONS[key] || unknownAction(raw);
}

// Where a label files the mail, as the words that follow its verb: a Gmail
// label as « Factures », an IMAP folder as dans « Factures ». Empty without a
// name.
export function labelPlace(labelName, { folders = false } = {}) {
  if (!labelName) return "";
  return folders ? ` dans « ${labelName} »` : ` « ${labelName} »`;
}

// Actions the user can trigger over a selection, in the order they appear in the
// bulk bar. `delete` is last and separated, so the destructive one is never the
// button next to the cursor's resting place.
export const BULK_ACTIONS = ["archive", "read", "star", "label", "delete"];

export const isDestructive = (raw) => actionMeta(raw).destructive === true;

// French agreement, which the toasts were getting wrong: "12 emails archivé".
// A past participle used as an attribute agrees in number, and 0 and 1 both take
// the singular.
export const plural = (n) => (n > 1 ? "s" : "");

export function pastParticiple(raw, count = 1, options) {
  const meta = actionMeta(raw, options);
  return count > 1 ? meta.pastPlural || meta.past : meta.past;
}
