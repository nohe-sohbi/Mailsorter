import React, { useEffect, useId, useRef, useState } from "react";
import {
  ruleService,
  accountService,
  labelService,
  apiError,
} from "../services/api";
import { useToast } from "../ui/Toast";
import { useConfirm } from "../ui/Confirm";
import { track } from "../lib/analytics";
import { cn } from "../ui/cn";
import Spinner from "../ui/Spinner";
import AddressLine from "../ui/AddressLine";
import { actionMeta, labelPlace } from "../ui/actions";
import { Toggle, EmptyState, ErrorState } from "../ui/primitives";
import { useHotel } from "../ui/hotel/HotelTheme";
import PageHead from "../components/hotel/PageHead";
import { useMailbox } from "../contexts/EmailContext";
import { useInstance } from "../contexts/InstanceContext";
import {
  Bolt,
  Trash,
  Tag,
  Check,
  X,
  Refresh,
  Search,
  ChevronDown,
  Copy,
  Download,
  Upload,
} from "../ui/icons";

const FIELDS = [
  { value: "from", label: "Expéditeur" },
  { value: "subject", label: "Sujet" },
  { value: "snippet", label: "Aperçu" },
  { value: "to", label: "Destinataire" },
  { value: "body", label: "Contenu" },
];

const OPERATORS = [
  { value: "contains", label: "contient" },
  { value: "notContains", label: "ne contient pas" },
  { value: "equals", label: "est égal à" },
  { value: "notEquals", label: "est différent de" },
  { value: "startsWith", label: "commence par" },
  { value: "endsWith", label: "finit par" },
  { value: "regex", label: "correspond à (regex)" },
  { value: "olderThan", label: "plus vieux que (jours)" },
  { value: "newerThan", label: "plus récent que (jours)" },
];

// Temporal operators compare the email's age, so their value is a number of days
// rather than free text.
const isTemporalOperator = (op) => op === "olderThan" || op === "newerThan";

// The action *values* the backend understands for a rule. They are not all the
// canonical keys of ui/actions (a rule deletes with `trash`, the ledger logs
// `delete`): the values below are what we send, actionMeta only decides how they
// are drawn.
const ACTION_TYPES = ["archive", "trash", "label", "markRead", "star"];

const emptyRule = () => ({
  name: "",
  enabled: true,
  matchAll: true,
  conditions: [{ field: "from", operator: "contains", value: "" }],
  actions: [{ type: "archive", labelName: "" }],
  priority: 0,
});

const fieldLabel = (v) => FIELDS.find((f) => f.value === v)?.label || v;
// A rule's name as the screen shows it: the server's form (`nameShown`,
// protect.ShownText), which a rule made from a sender needs (its name holds
// the sender's address); the name as typed for a rule not reloaded yet.
const nameOf = (rule) => rule.nameShown ?? rule.name;
const operatorLabel = (v) => OPERATORS.find((o) => o.value === v)?.label || v;

// A condition's value can arrive from the API as a number (day counts), so it is
// normalised before any string work.
const conditionValue = (v) => String(v ?? "");

// Concrete examples beat an abstract "Valeur...": most people write their first
// rule by imitating the placeholder.
const valuePlaceholder = (c) => {
  if (isTemporalOperator(c.operator)) return "Ex. 30";
  if (c.operator === "regex") return "Ex. ^facture-\\d+";
  switch (c.field) {
    case "from":
      return "Ex. newsletter@acme.com ou @acme.com";
    case "to":
      return "Ex. moi+boulot@gmail.com";
    case "subject":
      return "Ex. Facture";
    case "snippet":
      return "Ex. se désabonner";
    case "body":
      return "Ex. numéro de commande";
    default:
      return "Valeur...";
  }
};

// effectiveActions gives a uniform action list for a rule from either shape: the
// new multi-action `actions` array, or the legacy single `action`/`labelName`.
const effectiveActions = (rule) =>
  rule.actions && rule.actions.length
    ? rule.actions
    : [{ type: rule.action || "archive", labelName: rule.labelName || "" }];

// normalizeForEdit ensures a rule loaded from the API always has an `actions`
// array the editor can mutate, regardless of how it was stored.
const normalizeForEdit = (rule) => ({
  ...rule,
  actions: effectiveActions(rule),
});

// LabelField: the user picks from their real labels, or over IMAP their own
// folders (`folders`, a label being a folder there), but stays free to name a
// new one. Typing blind was how a single typo ended up creating a second,
// near-identical label, so an unknown name is now announced *before* saving,
// instead of being discovered later in the mailbox.
function LabelField({
  value,
  onChange,
  labels,
  labelsKnown,
  listId,
  hintId,
  folders,
}) {
  const typed = (value || "").trim();
  const isNew = labelsKnown && typed !== "" && !labels.includes(typed);
  const what = folders ? "dossier" : "libellé";
  return (
    <div className="min-w-[180px] flex-1">
      <input
        className="input"
        list={listId}
        placeholder={
          labels.length ? `Choisissez ou créez un ${what}...` : "Ex. Factures"
        }
        value={value || ""}
        onChange={(e) => onChange(e.target.value)}
        aria-label={folders ? "Dossier où classer" : "Libellé à appliquer"}
        aria-describedby={isNew ? hintId : undefined}
        autoComplete="off"
      />
      {isNew && (
        <span
          id={hintId}
          className="mt-1.5 flex items-center gap-1 text-xs font-semibold text-caution-700"
        >
          <Tag size={12} /> Nouveau {what} : il sera créé dans votre boîte.
        </span>
      )}
    </div>
  );
}

// `labelsOk` is false while the mailbox is not known: "Étiqueter" is then not
// offered for a new action, since what it does depends on the mailbox. Over
// IMAP (`folders`) a label is a folder: the action reads "Classer" and files
// the mail there. An action that already labels (an imported rule) keeps its
// choice, so the list can still show it.
function RuleEditor({
  initial,
  onCancel,
  onSave,
  saving,
  labels,
  labelsKnown,
  labelsOk,
  folders,
}) {
  const [rule, setRule] = useState(initial);
  const toast = useToast();
  const uid = useId();
  const listId = `${uid}-labels`;

  const set = (patch) => setRule((r) => ({ ...r, ...patch }));
  const setCondition = (i, patch) =>
    setRule((r) => ({
      ...r,
      conditions: r.conditions.map((c, idx) =>
        idx === i ? { ...c, ...patch } : c,
      ),
    }));
  const addCondition = () =>
    setRule((r) => ({
      ...r,
      conditions: [
        ...r.conditions,
        { field: "subject", operator: "contains", value: "" },
      ],
    }));
  const removeCondition = (i) =>
    setRule((r) => ({
      ...r,
      conditions: r.conditions.filter((_, idx) => idx !== i),
    }));

  const setAction = (i, patch) =>
    setRule((r) => ({
      ...r,
      actions: r.actions.map((a, idx) => (idx === i ? { ...a, ...patch } : a)),
    }));
  // Switching an existing action to "label" has to give it a labelName: an
  // action created as `archive` has none, and the missing field used to crash
  // the validation below on `.trim()`.
  const setActionType = (i, type) =>
    setRule((r) => ({
      ...r,
      actions: r.actions.map((a, idx) =>
        idx === i
          ? {
              ...a,
              type,
              labelName: type === "label" ? a.labelName || "" : a.labelName,
            }
          : a,
      ),
    }));
  // Actions already chosen can't be picked again (except "label", which can
  // repeat with different names), which keeps the combo meaningful.
  const usedTypes = new Set(rule.actions.map((a) => a.type));
  // The label waits for the mailbox to be known; the star is offered on both.
  const whenKnown = (type) => type === "label";
  const offered = (type, current) => {
    if (whenKnown(type) && !labelsOk && current !== type) return false;
    return type === "label" || type === current || !usedTypes.has(type);
  };
  // What "+ Ajouter une action" adds: a label, which can repeat, or else the
  // first action not chosen yet.
  const nextType = labelsOk
    ? "label"
    : ACTION_TYPES.find((type) => !whenKnown(type) && !usedTypes.has(type));
  const addAction = () =>
    setRule((r) => ({
      ...r,
      actions: [...r.actions, { type: nextType, labelName: "" }],
    }));
  const removeAction = (i) =>
    setRule((r) => ({
      ...r,
      actions: r.actions.filter((_, idx) => idx !== i),
    }));

  const submit = () => {
    if (!rule.name.trim()) return toast.error("Donnez un nom à votre règle.");
    if (!rule.actions.length)
      return toast.error("Ajoutez au moins une action.");
    if (
      rule.actions.some(
        (a) => a.type === "label" && !(a.labelName || "").trim(),
      )
    )
      return toast.error("Indiquez le libellé à appliquer.");
    if (rule.conditions.some((c) => !conditionValue(c.value).trim()))
      return toast.error("Chaque condition doit avoir une valeur.");
    onSave(rule);
  };

  return (
    <div className="card space-y-5 p-6">
      <div className="grid gap-4 sm:grid-cols-2">
        <label className="block">
          <span className="mb-1 block text-sm font-semibold text-ink-700">
            Nom de la règle
          </span>
          <input
            className="input"
            placeholder="Ex. Archiver les newsletters Acme"
            value={rule.name}
            // The server's shown form no longer says this name.
            onChange={(e) =>
              set({ name: e.target.value, nameShown: undefined })
            }
          />
          {/* A name holding characters that hide or imitate (a sender rule
              keeps the address as written): what it is, in the server's
              shown form. */}
          {rule.nameShown !== undefined && rule.nameShown !== rule.name && (
            <span className="mt-1.5 block text-xs text-muted">
              Contient des caractères inhabituels, montré ainsi :{" "}
              <span className="font-mono break-all">{rule.nameShown}</span>
            </span>
          )}
        </label>
        <label className="block">
          <span className="mb-1 block text-sm font-semibold text-ink-700">
            Priorité
          </span>
          <input
            type="number"
            className="input"
            placeholder="Ex. 0"
            value={rule.priority}
            onChange={(e) =>
              set({ priority: parseInt(e.target.value, 10) || 0 })
            }
          />
          <span className="mt-1 block text-xs text-muted">
            Un email n'est traité que par{" "}
            <strong className="font-semibold text-ink-700">
              une seule règle
            </strong>{" "}
            : la première qui correspond gagne, les suivantes sont ignorées.
            Plus le nombre est petit, plus la règle passe tôt.
          </span>
        </label>
      </div>

      <div>
        <div className="mb-2 flex items-center justify-between">
          <span className="text-sm font-semibold text-ink-700">Conditions</span>
          <div className="flex items-center gap-1.5 text-xs">
            <button
              onClick={() => set({ matchAll: true })}
              aria-pressed={rule.matchAll}
              className={cn(
                "rounded-md px-2 py-1 font-semibold",
                rule.matchAll
                  ? "bg-brand-50 text-brand-700"
                  : "text-muted hover:bg-ink-100",
              )}
            >
              Toutes
            </button>
            <button
              onClick={() => set({ matchAll: false })}
              aria-pressed={!rule.matchAll}
              className={cn(
                "rounded-md px-2 py-1 font-semibold",
                !rule.matchAll
                  ? "bg-brand-50 text-brand-700"
                  : "text-muted hover:bg-ink-100",
              )}
            >
              Au moins une
            </button>
          </div>
        </div>
        <div className="space-y-2">
          {rule.conditions.map((c, i) => (
            <div key={i}>
              <div className="flex flex-wrap items-center gap-2">
                <select
                  className="select w-auto flex-none"
                  value={c.field}
                  onChange={(e) => setCondition(i, { field: e.target.value })}
                >
                  {FIELDS.map((f) => (
                    <option key={f.value} value={f.value}>
                      {f.label}
                    </option>
                  ))}
                </select>
                <select
                  className="select w-auto flex-none"
                  value={c.operator}
                  onChange={(e) =>
                    setCondition(i, { operator: e.target.value })
                  }
                >
                  {OPERATORS.map((o) => (
                    <option key={o.value} value={o.value}>
                      {o.label}
                    </option>
                  ))}
                </select>
                <input
                  className="input min-w-[140px] flex-1"
                  type={isTemporalOperator(c.operator) ? "number" : "text"}
                  min={isTemporalOperator(c.operator) ? 0 : undefined}
                  placeholder={
                    isTemporalOperator(c.operator)
                      ? "Nombre de jours... (ex. 30)"
                      : valuePlaceholder(c)
                  }
                  value={c.value}
                  // The server's shown form no longer says this value.
                  onChange={(e) =>
                    setCondition(i, {
                      value: e.target.value,
                      valueShown: undefined,
                    })
                  }
                />
                {rule.conditions.length > 1 && (
                  <button
                    onClick={() => removeCondition(i)}
                    className="btn-ghost btn-icon text-muted"
                    aria-label="Retirer la condition"
                  >
                    <X size={16} />
                  </button>
                )}
              </div>
              {/* A value holding characters that hide or imitate (a rule made
                  from a sender keeps the address as written): what it is,
                  in the server's shown form. */}
              {c.valueShown !== undefined && c.valueShown !== c.value && (
                <p className="mt-1.5 text-xs text-muted">
                  Contient des caractères inhabituels, montrés ainsi :{" "}
                  <span className="font-mono break-all">{c.valueShown}</span>
                </p>
              )}
              {/* Une regex mal comprise ne se voit pas : elle ne correspond
                  simplement à rien. L'exemple sert de garde-fou. */}
              {c.operator === "regex" && (
                <p className="mt-1.5 rounded-lg bg-info-50 px-3 py-2 text-xs text-info-700">
                  Motif avancé. Exemple :{" "}
                  <code className="font-mono font-semibold">
                    {"^facture-\\d+"}
                  </code>{" "}
                  reconnaît « facture-2024 » mais pas « ma facture ». Les
                  caractères{" "}
                  <code className="font-mono font-semibold">
                    {". * + ? ( ) [ ] \\"}
                  </code>{" "}
                  ont un sens spécial. Pour une recherche simple, préférez{" "}
                  <em>contient</em>.
                </p>
              )}
            </div>
          ))}
        </div>
        <button
          onClick={addCondition}
          className="mt-2 text-sm font-semibold text-brand-600 hover:text-brand-700"
        >
          + Ajouter une condition
        </button>
      </div>

      <div>
        <div className="mb-2 flex items-center justify-between">
          <span className="text-sm font-semibold text-ink-700">Actions</span>
          {/* Not the order written: the engine marks read and stars before it
              moves the mail (rules.ApplyOrder, rules.ApplyOrderOnFolders in
              the backend). Over IMAP classifying moves the mail too, and a
              mail moves once, chosen by what the rule means. */}
          <span className="text-xs text-muted">
            {folders ? (
              <>
                Sur cette boîte, un mail ne va qu'à un endroit : la corbeille si
                la règle supprime, sinon le dossier si elle classe, sinon
                l'archive.
              </>
            ) : (
              <>
                {labelsOk ? "Lu, favori et étiquette" : "Lu et favori"} d'abord,
                puis le rangement (<em>Archiver</em> ou <em>Supprimer</em>)
              </>
            )}
          </span>
        </div>
        <div className="space-y-2">
          {rule.actions.map((a, i) => (
            <div key={i} className="flex flex-wrap items-start gap-2">
              <select
                className="select w-auto flex-none"
                value={a.type}
                onChange={(e) => setActionType(i, e.target.value)}
              >
                {ACTION_TYPES.filter(
                  (type) => !whenKnown(type) || offered(type, a.type),
                ).map((type) => (
                  <option
                    key={type}
                    value={type}
                    disabled={!offered(type, a.type)}
                  >
                    {actionMeta(type, { folders }).label}
                  </option>
                ))}
              </select>
              {a.type === "label" && (
                <LabelField
                  value={a.labelName}
                  onChange={(labelName) => setAction(i, { labelName })}
                  labels={labels}
                  labelsKnown={labelsKnown}
                  listId={listId}
                  hintId={`${uid}-new-label-${i}`}
                  folders={folders}
                />
              )}
              {rule.actions.length > 1 && (
                <button
                  onClick={() => removeAction(i)}
                  className="btn-ghost btn-icon text-muted"
                  aria-label="Retirer l'action"
                >
                  <X size={16} />
                </button>
              )}
            </div>
          ))}
        </div>
        {rule.actions.length < ACTION_TYPES.length && nextType && (
          <button
            onClick={addAction}
            className="mt-2 text-sm font-semibold text-brand-600 hover:text-brand-700"
          >
            + Ajouter une action
          </button>
        )}
        {/* Une seule liste pour tous les champs de libellé de l'éditeur. */}
        <datalist id={listId}>
          {labels.map((name) => (
            <option key={name} value={name} />
          ))}
        </datalist>
      </div>

      <div className="flex items-center justify-end gap-2">
        <button onClick={onCancel} className="btn-secondary">
          Annuler
        </button>
        <button onClick={submit} disabled={saving} className="btn-primary">
          {saving ? <Spinner size={16} /> : <Check size={16} />} Enregistrer
        </button>
      </div>
    </div>
  );
}

// `folders` is a mailbox where a label is a folder (IMAP): a rule that labels
// reads "Classer dans « Factures »" there.
function RuleCard({
  rule,
  position,
  total,
  onToggle,
  onEdit,
  onDelete,
  onDuplicate,
  onMove,
  reordering,
  folders,
}) {
  const actions = effectiveActions(rule);
  const meta = actionMeta(actions[0].type, { folders });
  return (
    <div className="card flex items-start justify-between gap-4 p-5">
      <div className="min-w-0">
        <div className="flex items-center gap-2.5">
          {/* Le rang, pas la priorité brute : « 1re » dit ce qui compte
              (elle passe avant les autres), le nombre stocké ne le dit pas. */}
          {total > 1 && (
            <span
              className="flex h-6 w-6 shrink-0 items-center justify-center rounded-md bg-ink-100 text-xs font-bold text-ink-600"
              title={`${position + 1}e règle évaluée`}
              aria-hidden
            >
              {position + 1}
            </span>
          )}
          <span
            className={cn(
              "flex h-8 w-8 shrink-0 items-center justify-center rounded-lg",
              meta.chip,
            )}
          >
            <meta.Icon size={16} />
          </span>
          {/* Never cut: a rule made from a sender is named after its
              address ("Expéditeur : x@paypal.com.verification...evil.io"),
              whose end must show. A long name wraps. */}
          <h3 className="min-w-0 font-bold text-ink-900 [overflow-wrap:anywhere]">
            {nameOf(rule)}
          </h3>
          {!rule.enabled && (
            <span className="chip bg-ink-100 text-ink-500">En pause</span>
          )}
        </div>
        <p className="mt-2 text-sm text-ink-500">
          <span className="font-medium text-ink-600">
            {rule.matchAll ? "Si toutes" : "Si au moins une"}
          </span>{" "}
          :{" "}
          {rule.conditions.map((c, i) => (
            <span key={i}>
              {i > 0 && <span className="text-subtle"> · </span>}
              {fieldLabel(c.field)} {operatorLabel(c.operator)} «
              {c.valueShown ?? c.value}»
            </span>
          ))}
          <span className="text-subtle"> → </span>
          {actions.map((a, i) => (
            <span key={i} className="font-semibold text-ink-700">
              {i > 0 && <span className="font-normal text-subtle"> + </span>}
              {actionMeta(a.type, { folders }).label}
              {a.type === "label" ? labelPlace(a.labelName, { folders }) : ""}
            </span>
          ))}
        </p>
        {rule.appliedCount > 0 && (
          <p className="mt-1 text-xs text-muted">
            Appliquée {rule.appliedCount} fois
          </p>
        )}
      </div>
      <div className="flex shrink-0 items-center gap-1.5">
        {total > 1 && (
          // Monter/descendre plutôt qu'un champ « priorité » : l'ordre décide
          // quelle règle gagne, et personne ne veut le calculer à la main.
          <div className="flex flex-col">
            <button
              onClick={() => onMove(-1)}
              disabled={position === 0 || reordering}
              className="btn-ghost btn-icon h-6 w-6 rounded-md text-muted disabled:opacity-30"
              aria-label={`Faire passer « ${nameOf(rule)} » avant`}
              title="Évaluer cette règle plus tôt"
            >
              <ChevronDown size={14} className="rotate-180" />
            </button>
            <button
              onClick={() => onMove(1)}
              disabled={position === total - 1 || reordering}
              className="btn-ghost btn-icon h-6 w-6 rounded-md text-muted disabled:opacity-30"
              aria-label={`Faire passer « ${nameOf(rule)} » après`}
              title="Évaluer cette règle plus tard"
            >
              <ChevronDown size={14} />
            </button>
          </div>
        )}
        <Toggle
          id={`rule-${rule.id}-enabled`}
          checked={!!rule.enabled}
          onChange={onToggle}
          // Le nom du commutateur reste dans la carte : le libellé visible est le
          // titre de la règle, mais un lecteur d'écran l'entendrait hors contexte.
          label={
            <span className="sr-only">{`Activer la règle « ${nameOf(rule)} »`}</span>
          }
        />
        <button onClick={onEdit} className="btn-ghost btn-sm">
          Modifier
        </button>
        <button
          onClick={onDuplicate}
          className="btn-ghost btn-sm btn-icon text-muted hover:text-brand-600"
          aria-label={`Dupliquer la règle « ${nameOf(rule)} »`}
          title="Dupliquer (la copie arrive en pause)"
        >
          <Copy size={16} />
        </button>
        <button
          onClick={onDelete}
          className="btn-ghost btn-sm btn-icon text-muted hover:text-danger-600"
          aria-label="Supprimer la règle"
        >
          <Trash size={16} />
        </button>
      </div>
    </div>
  );
}

function Rules() {
  const toast = useToast();
  const hotel = useHotel();
  const confirm = useConfirm();
  const [rules, setRules] = useState(null);
  const [error, setError] = useState(null);
  const [editing, setEditing] = useState(null); // rule object (with id) or 'new'
  const [saving, setSaving] = useState(false);
  const [applying, setApplying] = useState(false);
  const [previewing, setPreviewing] = useState(false);
  const [preview, setPreview] = useState(null); // { scanned, willApply, byRule, samples }
  const [autoApply, setAutoApply] = useState(false);
  const [reordering, setReordering] = useState(false);
  const [importing, setImporting] = useState(false);
  const fileRef = useRef(null);
  const [labels, setLabels] = useState([]);
  // Distinct from `labels.length`: tant que l'appel n'a pas abouti, on ne peut
  // pas affirmer qu'un libellé saisi n'existe pas.
  const [labelsKnown, setLabelsKnown] = useState(false);
  // Rules run on both transports: the preview, "Appliquer maintenant" and the
  // run at each sync (over IMAP it sorts the mails that arrive). A rule labels
  // on both too (`labelsOk`): over IMAP a label is a folder (`isImap`), which
  // the rule files the mail in, made when there is none. The quota is
  // mentioned only where there is one. While the mailbox is not known, the
  // page describes what a rule says, never that it sorts by itself
  // (`rulesRun`).
  const { known, isImap } = useMailbox();
  const rulesRun = known;
  const labelsOk = known;
  const { selfHosted } = useInstance();

  const load = () => {
    ruleService
      .getRules()
      .then((r) => {
        setRules(r.data.rules || []);
        setError(null);
      })
      .catch((err) =>
        setError(
          err.response?.data?.trim?.() ||
            "Vos règles n'ont pas pu être récupérées.",
        ),
      );
  };

  useEffect(() => {
    load();
    accountService
      .getSettings()
      .then((r) => setAutoApply(!!r.data.autoApplyRules))
      .catch(() => {});
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Les libellés sont chargés une fois pour toute la page, dès que la boîte
  // est connue : en IMAP ce sont ses dossiers à elle. Un échec est
  // silencieux : l'éditeur retombe alors sur la saisie libre.
  useEffect(() => {
    if (!known) return;
    labelService
      .list()
      .then((r) => {
        const list = Array.isArray(r.data) ? r.data : [];
        setLabels(
          list
            .filter((l) => l && l.type === "user" && l.name)
            .map((l) => l.name)
            .sort((a, b) => a.localeCompare(b, "fr")),
        );
        setLabelsKnown(true);
      })
      .catch(() => {});
  }, [known]);

  const save = async (rule) => {
    setSaving(true);
    try {
      if (rule.id) await ruleService.updateRule(rule.id, rule);
      else {
        await ruleService.createRule(rule);
        track("rule_created", { source: "editor" });
      }
      toast.success("Règle enregistrée.");
      setEditing(null);
      load();
    } catch (err) {
      toast.error(apiError(err, "Échec de l'enregistrement."));
    } finally {
      setSaving(false);
    }
  };

  const toggle = async (rule) => {
    try {
      await ruleService.updateRule(rule.id, {
        ...rule,
        enabled: !rule.enabled,
      });
      load();
    } catch {
      toast.error("Échec de la mise à jour.");
    }
  };

  const remove = async (rule) => {
    if (
      !(await confirm({
        title: "Supprimer cette règle ?",
        message: `« ${nameOf(rule)} » sera définitivement supprimée. Les emails qu'elle a déjà triés ne changent pas.`,
        confirmLabel: "Supprimer la règle",
        danger: true,
      }))
    )
      return;
    try {
      await ruleService.deleteRule(rule.id);
      toast.success("Règle supprimée.");
      load();
    } catch {
      toast.error("Échec de la suppression.");
    }
  };

  // Reordering is optimistic: the list is what the user just dragged into
  // place, and a failure puts the server's order back rather than leaving the
  // screen disagreeing with the engine.
  const move = async (index, delta) => {
    const target = index + delta;
    if (!rules || target < 0 || target >= rules.length) return;
    const next = [...rules];
    [next[index], next[target]] = [next[target], next[index]];
    const previous = rules;
    setRules(next);
    setReordering(true);
    try {
      await ruleService.reorder(next.map((r) => r.id));
      track("rules_reordered", { count: next.length });
    } catch (err) {
      setRules(previous);
      toast.error(apiError(err, "L'ordre n'a pas pu être enregistré."));
    } finally {
      setReordering(false);
    }
  };

  const duplicate = async (rule) => {
    try {
      const { data } = await ruleService.duplicate(rule.id);
      track("rule_duplicated");
      // The name as the screen shows it: a sender rule's holds an address.
      toast.success(`« ${data.nameShown ?? data.name} » créée, en pause.`);
      load();
    } catch (err) {
      toast.error(apiError(err, "Duplication impossible."));
    }
  };

  // Export and import both go through the browser rather than a link: the
  // routes are session-authenticated, so an <a href> would get a 401.
  const exportRules = async () => {
    try {
      const { data } = await ruleService.exportRules();
      const blob = new Blob([JSON.stringify(data, null, 2)], {
        type: "application/json",
      });
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = `mailsorter-regles-${new Date().toISOString().slice(0, 10)}.json`;
      document.body.appendChild(link);
      link.click();
      link.remove();
      setTimeout(() => URL.revokeObjectURL(url), 60000);
      track("rules_exported", { count: (data.rules || []).length });
      toast.success(`${(data.rules || []).length} règle(s) exportée(s).`);
    } catch (err) {
      toast.error(apiError(err, "Export impossible."));
    }
  };

  const importRules = async (event) => {
    const file = event.target.files?.[0];
    // Reset immediately: without it, re-picking the same file fires no change
    // event and the import silently does nothing the second time.
    event.target.value = "";
    if (!file) return;

    setImporting(true);
    try {
      const text = await file.text();
      let doc;
      try {
        doc = JSON.parse(text);
      } catch {
        toast.error("Ce fichier n'est pas un JSON valide.");
        return;
      }
      const { data } = await ruleService.importRules(doc);
      track("rules_imported", { count: data.imported });
      toast.success(
        `${data.imported} règle(s) importée(s), à la suite des vôtres.`,
      );
      load();
    } catch (err) {
      toast.error(apiError(err, "Import impossible."));
    } finally {
      setImporting(false);
    }
  };

  const applyNow = async () => {
    setApplying(true);
    try {
      const { data } = await ruleService.apply();
      track("rules_applied", { applied: data.applied, scanned: data.scanned });
      if (data.applied > 0)
        toast.success(`${data.applied} email(s) traité(s) par vos règles. 🎯`);
      else toast.info(`Aucun email à traiter (${data.scanned} analysés).`);
      setPreview(null);
      load();
    } catch (err) {
      toast.error(apiError(err, "Impossible d'appliquer les règles."));
    } finally {
      setApplying(false);
    }
  };

  const runPreview = async () => {
    setPreviewing(true);
    try {
      const { data } = await ruleService.preview();
      setPreview(data);
      if (data.willApply === 0)
        toast.info(`Aucun email concerné (${data.scanned} analysés).`);
    } catch {
      toast.error("Aperçu impossible.");
    } finally {
      setPreviewing(false);
    }
  };

  const toggleAutoApply = async (next) => {
    setAutoApply(next); // optimistic
    try {
      await accountService.updateSettings({ autoApplyRules: next });
      toast.success(
        next
          ? "Application automatique activée : vos règles s'appliqueront à chaque synchronisation."
          : "Application automatique désactivée.",
      );
    } catch {
      setAutoApply(!next); // revert
      toast.error("Mise à jour impossible.");
    }
  };

  const enabledCount = (rules || []).filter((r) => r.enabled).length;
  const hasRules = !error && rules && rules.length > 0;

  // Aperçu and Appliquer, in the classic header or on the hotel's floor head.
  const ruleTools = (
    <>
      <button
        onClick={runPreview}
        disabled={previewing || enabledCount === 0}
        className="btn-secondary"
        title="Voir ce que feraient vos règles, sans rien modifier"
      >
        {previewing ? <Spinner size={16} /> : <Search size={16} />} Aperçu
      </button>
      <button
        onClick={applyNow}
        disabled={applying || enabledCount === 0}
        className="btn-primary"
      >
        {applying ? <Spinner size={16} /> : <Refresh size={16} />} Appliquer
        maintenant
      </button>
    </>
  );

  return (
    <div className="mx-auto max-w-3xl px-4 py-10 sm:px-6">
      {hotel ? (
        <PageHead
          floor="/rules"
          title="Règles de tri"
          sub={
            !rulesRun
              ? "Les évidences n'ont pas besoin d'IA. Écrivez-les une fois en règles."
              : selfHosted
                ? "Les évidences n'ont pas besoin d'IA. Vos règles trient sans le modèle."
                : "Les évidences n'ont pas besoin d'IA. Vos règles trient sans le modèle, et ne touchent pas à votre quota."
          }
        >
          {hasRules && rulesRun && ruleTools}
        </PageHead>
      ) : (
        <div className="mb-6 flex items-end justify-between gap-4">
          <div>
            <span className="chip mb-2 bg-brand-50 text-brand-700">
              <Bolt size={14} />{" "}
              {rulesRun ? "Tri automatique, sans IA" : "Vos évidences, sans IA"}
            </span>
            <h1 className="font-display text-2xl font-extrabold tracking-tight text-ink-900">
              Règles de tri
            </h1>
            <p className="mt-1 max-w-lg text-sm text-ink-500">
              {!rulesRun
                ? "Encodez vos cas évidents une fois : chaque règle dit quoi faire des emails qui lui correspondent."
                : selfHosted
                  ? "Encodez vos cas évidents une fois : les règles s'appliquent instantanément, sans IA."
                  : "Encodez vos cas évidents une fois : les règles s'appliquent instantanément, gratuitement et sans consommer votre quota IA."}
            </p>
          </div>
          {hasRules && rulesRun && (
            <div className="flex shrink-0 items-center gap-2">{ruleTools}</div>
          )}
        </div>
      )}

      {hasRules && rulesRun && (
        <div className="card mb-5 flex items-center gap-3 p-4">
          <span
            className={cn(
              "flex h-9 w-9 shrink-0 items-center justify-center rounded-lg",
              autoApply
                ? "bg-brand-50 text-brand-600"
                : "bg-ink-100 text-muted",
            )}
          >
            <Bolt size={18} />
          </span>
          <div className="min-w-0 flex-1">
            <Toggle
              id="auto-apply-rules"
              checked={autoApply}
              onChange={toggleAutoApply}
              label="Appliquer à chaque synchronisation"
              description={
                selfHosted
                  ? "Vos règles trient automatiquement les nouveaux emails à chaque synchronisation de la boîte, sans IA."
                  : "Vos règles trient automatiquement les nouveaux emails à chaque synchronisation de la boîte, sans IA et sans quota."
              }
            />
          </div>
        </div>
      )}

      {preview && (
        <div className="card mb-5 p-5">
          <div className="mb-3 flex items-center justify-between gap-3">
            <h3 className="flex items-center gap-2 font-bold text-ink-900">
              <Search size={16} className="text-brand-500" /> Aperçu :{" "}
              {preview.willApply} email{preview.willApply > 1 ? "s" : ""} sur{" "}
              {preview.scanned}
            </h3>
            <button
              onClick={() => setPreview(null)}
              className="btn-ghost btn-sm btn-icon text-muted"
              aria-label="Fermer l'aperçu"
            >
              <X size={16} />
            </button>
          </div>
          {preview.willApply === 0 ? (
            <p className="text-sm text-ink-500">
              Aucun email de votre boîte ne correspond à vos règles actives.
            </p>
          ) : (
            <>
              <div className="flex flex-wrap gap-2">
                {(preview.byRule || []).map((h) => {
                  const meta = actionMeta(h.action, { folders: isImap });
                  return (
                    // The name in the server's shown form, never cut: a rule
                    // made from a sender is named after its address.
                    <span
                      key={h.ruleName}
                      className={cn(
                        "chip max-w-full [overflow-wrap:anywhere]",
                        meta.chip,
                      )}
                    >
                      <meta.Icon size={13} className="shrink-0" />{" "}
                      {h.ruleNameShown ?? h.ruleName}{" "}
                      <span className="whitespace-nowrap">· {h.matched}</span>
                    </span>
                  );
                })}
              </div>
              <ul className="mt-3 space-y-1.5 border-t border-hairline pt-3">
                {(preview.samples || []).map((s, i) => (
                  <li
                    key={i}
                    className="flex items-start gap-2 text-xs text-ink-500"
                  >
                    {effectiveActions(s).map((a, j) => (
                      <span
                        key={j}
                        className={cn("chip shrink-0", actionMeta(a.type).chip)}
                      >
                        {actionMeta(a.type, { folders: isImap }).label}
                        {a.type === "label"
                          ? labelPlace(a.labelName, { folders: isImap })
                          : ""}
                      </span>
                    ))}
                    {/* The subject, then the sender on a line of its own: an
                        address (the server says so) keeps its domain whole. */}
                    <span className="min-w-0 flex-1">
                      <span className="block truncate font-medium text-ink-700">
                        {s.subject || "(sans objet)"}
                      </span>
                      {s.senderLabelIsAddress ? (
                        <AddressLine value={s.senderLabel} />
                      ) : (
                        <span className="block truncate">{s.senderLabel}</span>
                      )}
                    </span>
                  </li>
                ))}
              </ul>
              <p className="mt-3 text-xs text-muted">
                Aperçu en lecture seule : rien n'a été modifié dans votre boîte.
              </p>
            </>
          )}
        </div>
      )}

      {editing === "new" && (
        <div className="mb-5">
          <RuleEditor
            initial={emptyRule()}
            saving={saving}
            labels={labels}
            labelsKnown={labelsKnown}
            labelsOk={labelsOk}
            folders={isImap}
            onCancel={() => setEditing(null)}
            onSave={save}
          />
        </div>
      )}

      {error ? (
        <div className="card">
          <ErrorState
            title="Impossible de charger vos règles"
            message={error}
            onRetry={load}
          />
        </div>
      ) : rules === null ? (
        <div className="flex justify-center py-16">
          <Spinner size={24} className="text-brand-500" />
        </div>
      ) : rules.length === 0 && editing !== "new" ? (
        <div className="card">
          <EmptyState
            Icon={Bolt}
            scene={{ prop: "signpost", color: "#2F6F73" }}
            hotelTitle="Aucune règle pour l'instant."
            hotelDescription={
              !rulesRun
                ? "Une règle dit quoi faire de ce qui revient chaque semaine (l'archiver, le supprimer, le marquer comme lu). Sans IA."
                : selfHosted
                  ? `Une règle ${isImap ? "archive, classe ou supprime" : "archive, étiquette ou supprime"} toute seule ce qui revient chaque semaine. Sans IA.`
                  : `Une règle ${isImap ? "archive, classe ou supprime" : "archive, étiquette ou supprime"} toute seule ce qui revient chaque semaine. Sans IA, sans quota.`
            }
            title="Aucune règle pour l'instant"
            description={
              rulesRun
                ? `Créez votre première règle pour ${isImap ? "archiver, classer dans un dossier ou supprimer" : "archiver, étiqueter ou supprimer"} automatiquement les emails récurrents.`
                : "Créez votre première règle pour dire quoi faire des emails récurrents : les archiver, les supprimer ou les marquer comme lus."
            }
            action={
              <button onClick={() => setEditing("new")} className="btn-primary">
                + Créer une règle
              </button>
            }
          />
        </div>
      ) : (
        <div className="space-y-3">
          {/* La règle du premier match gagne change tout : sans elle, on croit
              que les règles se cumulent sur un même email. */}
          {rules.length > 1 && (
            <p className="text-xs text-muted">
              Un email n'est traité que par la première règle qui correspond
              (priorité la plus petite d'abord).
            </p>
          )}
          {rules.map((rule) =>
            editing && editing.id === rule.id ? (
              <RuleEditor
                key={rule.id}
                initial={normalizeForEdit(rule)}
                saving={saving}
                labels={labels}
                labelsKnown={labelsKnown}
                labelsOk={labelsOk}
                folders={isImap}
                onCancel={() => setEditing(null)}
                onSave={save}
              />
            ) : (
              <RuleCard
                key={rule.id}
                rule={rule}
                position={rules.indexOf(rule)}
                total={rules.length}
                reordering={reordering}
                onToggle={() => toggle(rule)}
                onEdit={() => setEditing(rule)}
                onDelete={() => remove(rule)}
                onDuplicate={() => duplicate(rule)}
                onMove={(delta) => move(rules.indexOf(rule), delta)}
                folders={isImap}
              />
            ),
          )}
        </div>
      )}

      {hasRules && editing !== "new" && (
        <button
          onClick={() => setEditing("new")}
          className="btn-secondary mt-4 w-full"
        >
          + Nouvelle règle
        </button>
      )}

      {/* Sauvegarder / transporter un ruleset. Volontairement en bas de page :
          c'est une opération d'entretien, pas le geste quotidien. */}
      {!error && rules !== null && (
        <div className="mt-8 flex flex-wrap items-center gap-3 border-t border-hairline pt-5">
          <span className="text-xs text-muted">
            Vos règles vous appartiennent : emportez-les, sauvegardez-les,
            rejouez-les ailleurs.
          </span>
          <div className="ml-auto flex items-center gap-2">
            <button
              onClick={exportRules}
              disabled={rules.length === 0}
              className="btn-ghost btn-sm"
              title="Télécharger vos règles au format JSON"
            >
              <Download size={15} /> Exporter
            </button>
            <button
              onClick={() => fileRef.current?.click()}
              disabled={importing}
              className="btn-ghost btn-sm"
              title="Ajouter les règles d'un fichier exporté"
            >
              {importing ? <Spinner size={15} /> : <Upload size={15} />}{" "}
              Importer
            </button>
            <input
              ref={fileRef}
              type="file"
              accept="application/json,.json"
              onChange={importRules}
              className="hidden"
              aria-hidden="true"
              tabIndex={-1}
            />
          </div>
        </div>
      )}
    </div>
  );
}

export default Rules;
