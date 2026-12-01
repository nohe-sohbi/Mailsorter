import React, { useCallback, useEffect, useState, useRef } from "react";
import { accountService, apiError } from "../services/api";
import { useToast } from "../ui/Toast";
import { useConfirm } from "../ui/Confirm";
import { actionMeta, labelPlace } from "../ui/actions";
import { EmptyState, ErrorState, LiveAnnouncer } from "../ui/primitives";
import { History as HistoryIcon, Undo, Search } from "../ui/icons";
import Spinner from "../ui/Spinner";
import { cn } from "../ui/cn";
import { useHotel } from "../ui/hotel/HotelTheme";
import PageHead from "../components/hotel/PageHead";
import { useMailbox } from "../contexts/EmailContext";
import AddressLine from "../ui/AddressLine";

// Une page à la fois : le serveur plafonne à 200, mais 50 lignes remplissent
// déjà l'écran et rendent « Charger plus » utile plutôt que décoratif.
const PAGE_SIZE = 50;

// Où l'action a été décidée : l'attribution honnête du ledger.
const SOURCE_LABELS = {
  direct: "Action directe",
  rule: "Règle",
  ai: "IA",
  "ai-auto": "Auto-pilote IA",
  bulk: "Action en masse",
  snooze: "Report",
  unsubscribe: "Désabonnement",
  undo: "Annulation",
};

// Le filtre est envoyé tel quel au serveur, qui compare la source à l'identique.
// Il faut donc une entrée par source réelle : « ai » seul laissait l'auto-pilote
// (`ai-auto`) et les annulations (`undo`) totalement hors d'atteinte.
const SOURCE_FILTERS = [
  { value: "", label: "Tout" },
  { value: "rule", label: "Règles" },
  { value: "ai", label: "IA" },
  { value: "ai-auto", label: "Auto-pilote" },
  { value: "bulk", label: "En masse" },
  { value: "direct", label: "Direct" },
  { value: "snooze", label: "Reports" },
  { value: "unsubscribe", label: "Désabos" },
  { value: "undo", label: "Annulations" },
];

function formatWhen(dateStr) {
  if (!dateStr) return "";
  const d = new Date(dateStr);
  if (Number.isNaN(d.getTime())) return "";
  const sameDay = d.toDateString() === new Date().toDateString();
  // toLocaleDateString ignore `hour`/`minute` : le jour même affichait donc la
  // date complète (« 01/08/2026 ») là où on ne voulait que l'heure.
  return sameDay
    ? d.toLocaleTimeString("fr-FR", { hour: "2-digit", minute: "2-digit" })
    : d.toLocaleString("fr-FR", {
        day: "numeric",
        month: "short",
        hour: "2-digit",
        minute: "2-digit",
      });
}

function fullWhen(dateStr) {
  if (!dateStr) return "";
  const d = new Date(dateStr);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleString("fr-FR", { dateStyle: "full", timeStyle: "short" });
}

// Le ledger n'a pas toujours porté l'identité du message, et le serveur ne peut
// la reconstituer que si l'email est encore en cache. Plutôt qu'une ligne muette
// (« Archivé · Règle · 14:32 », sans dire de quel email on parle), on nomme
// explicitement le trou.
const UNKNOWN_HINT =
  "Cette entrée est antérieure à l'enregistrement du sujet, ou l'email n'est plus en cache.";

// The hotel keeps the history as a register: one page, one heading per day,
// one line per act ("Le Monde archivé"), the way out at the end of the line.
function dayLabel(dateStr) {
  const d = new Date(dateStr);
  if (Number.isNaN(d.getTime())) return "Date inconnue";
  const today = new Date();
  const yesterday = new Date();
  yesterday.setDate(today.getDate() - 1);
  if (d.toDateString() === today.toDateString()) return "Aujourd'hui";
  if (d.toDateString() === yesterday.toDateString()) return "Hier";
  return d.toLocaleDateString("fr-FR", {
    weekday: "long",
    day: "numeric",
    month: "long",
  });
}

function timeOf(dateStr) {
  const d = new Date(dateStr);
  if (Number.isNaN(d.getTime())) return "";
  return d.toLocaleTimeString("fr-FR", { hour: "2-digit", minute: "2-digit" });
}

function byDay(entries) {
  const days = [];
  entries.forEach((e) => {
    const label = dayLabel(e.createdAt);
    const last = days[days.length - 1];
    if (last && last.label === label) last.entries.push(e);
    else days.push({ label, entries: [e] });
  });
  return days;
}

// Actions that have an inverse. When the server still says one of these
// cannot be undone, it is because it no longer can (on IMAP: past 30 days,
// a move Mailsorter cannot trace, a read change on a mail that left the
// inbox), not because the action has no inverse. Over IMAP a label is a
// folder, and filing there is undone like an archive.
const HAS_INVERSE = new Set(["archive", "delete", "trash", "read", "markRead"]);

const hasInverse = (e, folders) =>
  HAS_INVERSE.has(e.action) || (folders && e.action === "label");

// An action on another mailbox than the one connected now (`mailboxGone`: one
// disconnected or replaced since) is final: its mail number names a mail of
// the mailbox connected now.
const finalLabel = (e, folders, none = "Définitif") =>
  e.mailboxGone
    ? "Définitif"
    : hasInverse(e, folders)
      ? "Plus annulable"
      : none;

const finalHint = (e, folders) =>
  e.mailboxGone
    ? "Cette action concerne une boîte débranchée depuis."
    : hasInverse(e, folders)
      ? "Mailsorter ne peut plus annuler cette action d'ici : le mail a changé de place depuis, ou elle est trop ancienne."
      : "Cette action n'a pas d'inverse automatique.";

// What a line says was done: the verb in the past, and for a label where it
// filed the mail ("Classé dans « Factures »" over IMAP, where it is a folder).
const placeOf = (e, folders) =>
  e.action === "label" ? labelPlace(e.labelName, { folders }) : "";
// A report leaves the inbox and comes back to it: the ledger records it as an
// archive and an unarchive, which is what it does on the mailbox, but the
// person reads what they did: « Reporté », then « Revenu dans la boîte ».
const SNOOZE_PAST = { archive: "Reporté", unarchive: "Revenu dans la boîte" };
const verbOf = (e, folders) =>
  (e.source === "snooze" && SNOOZE_PAST[e.action]) ||
  actionMeta(e.action, { folders }).past;
const pastOf = (e, folders) => `${verbOf(e, folders)}${placeOf(e, folders)}`;
// Inside a sentence: the verb in lower case, the folder or label as the user
// named it (« classé dans « Livraisons » », not « livraisons »).
const pastInSentence = (e, folders) =>
  `${verbOf(e, folders).toLowerCase()}${placeOf(e, folders)}`;

// What the right-hand side of a row says. `undoOk` waits for the mailbox to be
// known: undo works on the Gmail API and on IMAP alike, a message Mailsorter
// moved remembering where it went.
function HotelRegister({ entries, undoing, onUndo, undoOk, folders }) {
  return (
    <div className="card px-5 pb-4 pt-1 sm:px-7">
      {byDay(entries).map((day) => (
        <section key={day.label} aria-label={day.label}>
          <h2 className="hd-reg__day">{day.label}</h2>
          <ul className="hd-reg">
            {day.entries.map((e) => {
              const identity = identityOf(e);
              const who = identity.sender || identity.title;
              return (
                <li
                  key={e.id}
                  className={cn("hd-reg__row", e.undone && "is-undone")}
                >
                  <time dateTime={e.createdAt} title={fullWhen(e.createdAt)}>
                    {timeOf(e.createdAt)}
                  </time>
                  <div className="hd-reg__what">
                    {identity.senderIsAddress ? (
                      <AddressLine
                        value={who}
                        inline
                        title={identity.address}
                      />
                    ) : (
                      <span
                        className={
                          identity.known ? undefined : "italic text-muted"
                        }
                        title={identity.known ? identity.address : UNKNOWN_HINT}
                      >
                        {who}
                      </span>
                    )}{" "}
                    <em>{pastInSentence(e, folders)}</em>
                    <small>
                      {identity.sender && identity.known
                        ? `${identity.title}. `
                        : ""}
                      {SOURCE_LABELS[e.source] || e.source}
                    </small>
                  </div>
                  {e.undoable && undoOk ? (
                    <button
                      onClick={() => onUndo(e)}
                      disabled={undoing === e.id}
                      className="hd-link"
                      title="Annuler cette action"
                    >
                      {undoing === e.id ? <Spinner size={13} /> : "Annuler"}
                    </button>
                  ) : e.undone || !e.undoable ? (
                    <span
                      className="text-xs text-muted"
                      title={e.undone ? undefined : finalHint(e, folders)}
                    >
                      {e.undone ? "Annulé" : finalLabel(e, folders)}
                    </span>
                  ) : (
                    <span />
                  )}
                </li>
              );
            })}
          </ul>
        </section>
      ))}
    </div>
  );
}

function identityOf(entry) {
  const subject = (entry.subject || "").trim();
  const from = (entry.from || "").trim();
  return {
    known: Boolean(subject || from),
    title: subject || (from ? "(Sans sujet)" : "Email non identifié"),
    // The server's forms (protect.Label, protect.ShownAddress), never the
    // From as written: the label in the row, the address in its tooltip.
    // An absent From says "Expéditeur illisible" too, as everywhere; an
    // entry with nothing known of its mail says nothing of a sender.
    sender: subject || from ? entry.senderLabel || "" : "",
    // The label is the sender's address (the server says so): laid out so
    // its domain is never cut (AddressLine).
    senderIsAddress: Boolean(from && entry.senderLabelIsAddress),
    address: entry.senderAddressShown || entry.senderLabel || "",
  };
}

function History() {
  const toast = useToast();
  const hotel = useHotel();
  const confirm = useConfirm();
  const [entries, setEntries] = useState([]);
  const [nextBefore, setNextBefore] = useState("");
  const [loading, setLoading] = useState(true);
  const [loadingMore, setLoadingMore] = useState(false);
  const [error, setError] = useState(null);
  const [source, setSource] = useState("");
  const [search, setSearch] = useState("");
  const [query, setQuery] = useState("");
  const [undoing, setUndoing] = useState(null);
  // Undo works on both transports; it only waits for the mailbox to be known.
  // Over IMAP a label is a folder (`folders`).
  const { known: undoOk, isImap: folders } = useMailbox();

  // Read inside async callbacks to tell whether the filter moved on since a
  // request was issued.
  const sourceRef = useRef(source);
  const queryRef = useRef(query);
  sourceRef.current = source;
  queryRef.current = query;

  // La recherche part au serveur : sans anti-rebond, taper « facture » ferait
  // sept requêtes dont six jetées, et l'ordre des réponses n'est pas garanti.
  useEffect(() => {
    const t = setTimeout(() => setQuery(search.trim()), 300);
    return () => clearTimeout(t);
  }, [search]);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const { data } = await accountService.getActionLog({
        source,
        q: query,
        limit: PAGE_SIZE,
      });
      setEntries(data.entries || []);
      setNextBefore(data.nextBefore || "");
    } catch (err) {
      // Une panne ne doit jamais se déguiser en « aucune action » : on retient
      // l'erreur pour rendre un état distinct, avec un vrai bouton Réessayer.
      setError(apiError(err, "L'historique n'a pas pu être chargé."));
      setEntries([]);
      setNextBefore("");
    } finally {
      setLoading(false);
    }
  }, [source, query]);

  useEffect(() => {
    load();
  }, [load]);

  const loadMore = async () => {
    if (!nextBefore || loadingMore) return;
    // The page being fetched belongs to the filter active when the click
    // happened. Changing source or search while it is in flight would otherwise
    // graft the tail of the old filter onto the new list, and overwrite the
    // cursor with one that no longer describes what is on screen.
    const filterAtCall = `${source}\u0000${query}`;
    setLoadingMore(true);
    try {
      const { data } = await accountService.getActionLog({
        source,
        q: query,
        limit: PAGE_SIZE,
        before: nextBefore,
      });
      if (filterAtCall !== `${sourceRef.current}\u0000${queryRef.current}`)
        return;
      const page = data.entries || [];
      // Le curseur est temporel : une action enregistrée entre deux pages peut
      // décaler la fenêtre, on dédoublonne sur l'id plutôt que d'afficher deux
      // fois la même ligne.
      setEntries((prev) => {
        const seen = new Set(prev.map((e) => e.id));
        return prev.concat(page.filter((e) => !seen.has(e.id)));
      });
      setNextBefore(data.nextBefore || "");
    } catch (err) {
      toast.error("Impossible de charger la suite de l'historique.");
    } finally {
      setLoadingMore(false);
    }
  };

  const handleUndo = async (entry) => {
    const identity = identityOf(entry);
    // Le ledger n'a pas d'inverse pour un inverse : une fois la ligne annulée,
    // le bouton disparaît définitivement. `danger` reste faux parce que l'effet
    // est restaurateur (l'email revient) - le peindre en rouge mentirait.
    if (
      !(await confirm({
        title: "Annuler cette action ?",
        message: `« ${identity.title} » : l'action « ${pastOf(entry, folders)} » sera défaite dans votre boîte.`,
        detail:
          "Cette annulation est définitive : elle ne pourra pas être refaite depuis l'historique.",
        confirmLabel: "Annuler l'action",
        cancelLabel: "Revenir",
        danger: false,
      }))
    ) {
      return;
    }

    setUndoing(entry.id);
    try {
      await accountService.undoAction(entry.id);
      // Reflect the reversal locally: this entry is now undone (no longer undoable).
      setEntries((prev) =>
        prev.map((e) =>
          e.id === entry.id ? { ...e, undone: true, undoable: false } : e,
        ),
      );
      toast.success("Action annulée, email restauré.");
    } catch (err) {
      // 409 = déjà annulée ailleurs (autre onglet, autre session) : la ligne
      // affichée est périmée, on la remet d'aplomb au lieu de laisser un bouton
      // qui échouera à chaque clic.
      // Sauf le 409 « plusieurs copies » (severalCopies) : rien n'a été annulé,
      // la ligne cesse seulement de proposer « Annuler », comme pour un 404.
      const severalCopies = Boolean(err.response?.data?.severalCopies);
      if (err.response?.status === 409 && !severalCopies) {
        setEntries((prev) =>
          prev.map((e) =>
            e.id === entry.id ? { ...e, undone: true, undoable: false } : e,
          ),
        );
      }
      // 404 = le mail n'est plus là où Mailsorter l'avait mis, ou l'action est
      // trop ancienne : le serveur ne la propose plus, la ligne non plus.
      if (err.response?.status === 404 || severalCopies) {
        setEntries((prev) =>
          prev.map((e) => (e.id === entry.id ? { ...e, undoable: false } : e)),
        );
      }
      toast.error(apiError(err, "Annulation impossible."));
    } finally {
      setUndoing(null);
    }
  };

  const filtered = Boolean(query) || Boolean(source);
  const plural = entries.length > 1 ? "s" : "";
  const announcement = loading
    ? ""
    : error
      ? "Historique indisponible."
      : `${entries.length} action${plural} affichée${plural}.`;

  return (
    <div className="mx-auto max-w-3xl px-4 py-10 sm:px-6">
      <LiveAnnouncer message={announcement} />

      {hotel ? (
        <PageHead
          floor="/history"
          title="Historique"
          sub={
            undoOk
              ? "Tout ce que Mailsorter a fait à votre place, et de quoi l'annuler."
              : "Tout ce que Mailsorter a fait à votre place."
          }
        />
      ) : (
        <div className="mb-6 flex items-center gap-3">
          <span className="flex h-11 w-11 items-center justify-center rounded-xl bg-brand-50 text-brand-600">
            <HistoryIcon size={22} />
          </span>
          <div>
            <h1 className="font-display text-2xl font-extrabold tracking-tight text-ink-900">
              Historique
            </h1>
            <p className="text-sm text-muted">
              {undoOk
                ? "Tout ce que Mailsorter a fait à votre place, et un bouton pour l'annuler."
                : "Tout ce que Mailsorter a fait à votre place."}
            </p>
          </div>
        </div>
      )}

      <div className="mb-5 space-y-3">
        <div className="relative">
          <Search
            size={16}
            className="pointer-events-none absolute left-3.5 top-1/2 -translate-y-1/2 text-subtle"
          />
          <input
            type="search"
            className="input pl-10"
            placeholder={
              hotel
                ? "Rechercher un sujet ou un expéditeur"
                : "Rechercher un sujet ou un expéditeur..."
            }
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            aria-label="Rechercher dans l'historique"
          />
        </div>

        {hotel ? (
          <div
            role="group"
            aria-label="Filtrer par origine"
            className="hd-tags"
          >
            {SOURCE_FILTERS.map((f) => (
              <button
                key={f.value}
                type="button"
                onClick={() => setSource(f.value)}
                aria-pressed={source === f.value}
                className="ht-tag is-plain"
              >
                {f.label}
              </button>
            ))}
          </div>
        ) : (
          <div
            role="group"
            aria-label="Filtrer par origine"
            className="flex flex-wrap gap-1.5"
          >
            {SOURCE_FILTERS.map((f) => (
              <button
                key={f.value}
                type="button"
                onClick={() => setSource(f.value)}
                aria-pressed={source === f.value}
                // Même base pour les deux états : seules les couleurs changent, donc
                // la barre de filtres ne se réaligne pas quand on clique.
                className={cn(
                  "btn-ghost btn-sm",
                  source === f.value &&
                    "bg-brand-fill text-white shadow-soft hover:bg-brand-fill-strong hover:text-white",
                )}
              >
                {f.label}
              </button>
            ))}
          </div>
        )}
      </div>

      {loading ? (
        <div className="flex min-h-[40vh] items-center justify-center">
          <Spinner size={28} className="text-brand-500" />
        </div>
      ) : error ? (
        <div className="card">
          <ErrorState
            title="Historique indisponible"
            message={error}
            onRetry={load}
          />
        </div>
      ) : entries.length === 0 ? (
        <div className="card">
          {filtered ? (
            <EmptyState
              Icon={Search}
              tone="neutral"
              title="Aucune action ne correspond"
              description="Essayez un autre mot-clé, ou revenez à l'historique complet."
              action={
                <button
                  className="btn-secondary"
                  onClick={() => {
                    setSearch("");
                    setSource("");
                  }}
                >
                  Tout afficher
                </button>
              }
            />
          ) : (
            <EmptyState
              Icon={HistoryIcon}
              scene={{ prop: "newspaper", color: "#7A2E3B" }}
              hotelTitle="Rien d'écrit pour l'instant."
              hotelDescription={
                undoOk
                  ? "Dès qu'un e-mail est trié, par vous, une règle ou l'IA, il est noté ici, avec de quoi l'annuler."
                  : "Dès qu'un e-mail est trié, par vous ou par l'IA, il est noté ici."
              }
              title="Aucune action pour l'instant"
              description={
                undoOk
                  ? "Dès que vous (ou l'auto-pilote) triez un email, l'action apparaîtra ici, avec une option pour la défaire."
                  : "Dès que vous triez un email, l'action apparaîtra ici."
              }
            />
          )}
        </div>
      ) : (
        <>
          <div className="mb-3 flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
            <p className="text-sm text-muted">
              <span className="font-semibold text-ink-900">
                {entries.length}
              </span>{" "}
              action{plural} affichée{plural}
              {nextBefore ? ", l'historique continue plus bas" : ""}
            </p>
            {undoOk && (
              <p className="text-xs text-muted">
                Les actions réversibles s'annulent d'un clic.
              </p>
            )}
          </div>

          {hotel ? (
            <HotelRegister
              entries={entries}
              undoing={undoing}
              onUndo={handleUndo}
              undoOk={undoOk}
              folders={folders}
            />
          ) : (
            <ul className="space-y-2.5">
              {entries.map((e) => {
                // A report and its return wear the report's icon, as they
                // read « Reporté » and « Revenu dans la boîte » (verbOf).
                const meta =
                  e.source === "snooze"
                    ? actionMeta("snooze")
                    : actionMeta(e.action, { folders });
                const Icon = meta.Icon;
                const identity = identityOf(e);
                return (
                  <li
                    key={e.id}
                    className="card flex items-start gap-3 p-3.5 animate-fade-up sm:items-center"
                  >
                    <span
                      aria-hidden="true"
                      className={cn(
                        "flex h-9 w-9 shrink-0 items-center justify-center rounded-lg",
                        meta.chip,
                      )}
                    >
                      <Icon size={17} />
                    </span>

                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-2">
                        <span
                          className={cn(
                            "truncate font-semibold",
                            identity.known
                              ? "text-ink-900"
                              : "italic text-muted",
                          )}
                          title={identity.known ? identity.title : UNKNOWN_HINT}
                        >
                          {identity.title}
                        </span>
                        {e.undone && (
                          <span className="chip shrink-0 bg-positive-50 text-positive-700">
                            Annulé
                          </span>
                        )}
                      </div>
                      <div className="mt-0.5 flex flex-wrap items-center gap-x-1.5 text-xs text-muted">
                        <span className="font-semibold text-ink-700">
                          {pastOf(e, folders)}
                        </span>
                        {identity.sender && (
                          <>
                            <span aria-hidden="true" className="text-subtle">
                              ·
                            </span>
                            {identity.senderIsAddress ? (
                              <AddressLine
                                value={identity.sender}
                                className="max-w-[16rem]"
                                title={identity.address}
                              />
                            ) : (
                              <span
                                className="max-w-[16rem] truncate"
                                title={identity.address}
                              >
                                {identity.sender}
                              </span>
                            )}
                          </>
                        )}
                        <span aria-hidden="true" className="text-subtle">
                          ·
                        </span>
                        <span>{SOURCE_LABELS[e.source] || e.source}</span>
                        <span aria-hidden="true" className="text-subtle">
                          ·
                        </span>
                        <time
                          dateTime={e.createdAt}
                          title={fullWhen(e.createdAt)}
                        >
                          {formatWhen(e.createdAt)}
                        </time>
                      </div>
                    </div>

                    {e.undoable && undoOk ? (
                      <button
                        onClick={() => handleUndo(e)}
                        disabled={undoing === e.id}
                        className="btn-secondary btn-sm shrink-0"
                        title="Annuler cette action"
                      >
                        {undoing === e.id ? (
                          <Spinner size={14} />
                        ) : (
                          <Undo size={14} />
                        )}{" "}
                        Annuler
                      </button>
                    ) : (
                      !e.undone &&
                      !e.undoable && (
                        <span
                          className="shrink-0 text-xs text-muted"
                          title={finalHint(e, folders)}
                        >
                          {finalLabel(e, folders, "Non réversible")}
                        </span>
                      )
                    )}
                  </li>
                );
              })}
            </ul>
          )}

          {nextBefore && (
            <div className="mt-5 flex justify-center">
              <button
                onClick={loadMore}
                disabled={loadingMore}
                className="btn-secondary"
              >
                {loadingMore && <Spinner size={16} />} Charger plus
              </button>
            </div>
          )}
        </>
      )}
    </div>
  );
}

export default History;
