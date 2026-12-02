import React, { useMemo } from "react";
import { canApplyVerdict } from "../landing/features";
import { EmptyState } from "../../ui/primitives";
import { actionMeta } from "../../ui/actions";
import { cn } from "../../ui/cn";
import AddressLine from "../../ui/AddressLine";
import Spinner from "../../ui/Spinner";
import { useHotel } from "../../ui/hotel/HotelTheme";
import { avatarText, avatarTone } from "./senderAvatar";
import { Archive, Bolt, Search, Sparkles, Trash, Users } from "../../ui/icons";

// The "Expéditeurs" tab of the inbox: who writes the most, and what can be
// done for a whole sender (learn it, its auto-pilot, a rule, sweep its mail).
// Drawn from props only: the actions are the inbox's, which also settles the
// AI's plan and the list after each of them.
//
// `filter` is held by the inbox, so it survives a switch to another tab and
// back, as it did when this lived there.
export function filterSenders(senders, filter) {
  const q = filter.trim().toLowerCase();
  if (!q) return senders;
  return senders.filter(
    (s) =>
      (s.senderEmail || "").toLowerCase().includes(q) ||
      (s.senderName || "").toLowerCase().includes(q),
  );
}

export default function SendersView({
  senders,
  filter,
  onFilter,
  known,
  can,
  analyzingSender,
  onToggleAutoApply,
  onAnalyze,
  onCreateRule,
  onApplyBulk,
}) {
  const hotel = useHotel();
  const shown = useMemo(
    () => filterSenders(senders, filter),
    [senders, filter],
  );
  return (
    <div className="space-y-3">
      {senders.length > 4 && (
        <div className="relative">
          <Search
            size={16}
            className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-subtle"
          />
          <input
            value={filter}
            onChange={(e) => onFilter(e.target.value)}
            placeholder="Filtrer les expéditeurs..."
            aria-label="Filtrer les expéditeurs"
            className="input pl-10"
          />
        </div>
      )}
      {shown.length === 0 ? (
        <div className="card">
          <EmptyState
            Icon={Users}
            title={
              filter
                ? "Aucun expéditeur ne correspond"
                : "Aucun expéditeur pour l'instant"
            }
            description={
              filter
                ? "Essayez un autre terme."
                : "Synchronisez votre boîte pour voir qui vous écrit le plus."
            }
          />
        </div>
      ) : (
        shown.map((sender) => {
          const pref = sender.preference;
          const prefMeta = pref ? actionMeta(pref.defaultAction) : null;
          return (
            <div
              key={sender.senderEmail}
              className="card flex flex-wrap items-center gap-3 p-4"
            >
              <span
                className={cn(
                  "flex h-11 w-11 shrink-0 items-center justify-center rounded-full text-sm font-bold text-white",
                  avatarTone(hotel, sender.senderEmail),
                )}
                aria-hidden
              >
                {avatarText(
                  hotel,
                  sender.senderName || sender.senderEmailShown,
                )}
              </span>
              <div className="min-w-0 flex-1">
                {/* The server's shown forms (`senderName`, `senderEmailShown`):
                      `senderEmail` is the card's key, the raw From, and is
                      sent back, never shown. */}
                {sender.senderNameIsAddress || !sender.senderName ? (
                  <AddressLine
                    value={sender.senderName || sender.senderEmailShown}
                    className="font-semibold text-ink-900"
                  />
                ) : (
                  <div className="truncate font-semibold text-ink-900">
                    {sender.senderName}
                  </div>
                )}
                {/* No address for a From that names no sender: its
                      name line says "Expéditeur illisible". */}
                {sender.senderEmailShown && (
                  <AddressLine
                    value={sender.senderEmailShown}
                    className="text-xs text-muted"
                  />
                )}
              </div>
              <span className="chip bg-ink-100 text-ink-700">
                {sender.emailCount} emails
              </span>
              {/* A From that names no sender ("Expéditeur illisible",
                    `senderUnreadable`) has no sender to act for: no
                    analysis, auto-pilot, rule or sweep, which the server
                    refuses anyway (422). */}
              {sender.senderUnreadable ? null : pref ? (
                <>
                  <span className={cn("chip", prefMeta.chip)}>
                    <prefMeta.Icon size={13} />
                    {prefMeta.label}
                  </span>
                  {/* The auto-pilot applies this verdict at each sort,
                        on both transports (over IMAP a label files into
                        the folder of that name), once the mailbox is
                        known (canApplyVerdict). */}
                  {known && canApplyVerdict(pref.defaultAction, known) && (
                    <button
                      onClick={() => onToggleAutoApply(sender)}
                      aria-pressed={Boolean(pref.autoApply)}
                      className={cn(
                        "chip transition-colors",
                        pref.autoApply
                          ? "bg-positive-100 text-positive-700"
                          : "bg-ink-100 text-ink-700 hover:bg-ink-200",
                      )}
                      title="Appliquer automatiquement à chaque tri"
                    >
                      <Bolt size={13} /> Auto-pilote{" "}
                      {pref.autoApply ? "activé" : "désactivé"}
                    </button>
                  )}
                </>
              ) : (
                <button
                  onClick={() => onAnalyze(sender)}
                  disabled={analyzingSender === sender.senderEmail}
                  className="btn-secondary btn-sm"
                >
                  {analyzingSender === sender.senderEmail ? (
                    <Spinner size={16} />
                  ) : (
                    <Sparkles size={16} />
                  )}
                  Analyser
                </button>
              )}
              {/* Archiving or deleting all of a sender's mail, and a
                    rule, work on both transports once the mailbox is
                    known; never for a sender that does not read. */}
              {known && !sender.senderUnreadable && (
                <div className="flex items-center gap-0.5">
                  {can("rules") && (
                    <button
                      onClick={() => onCreateRule(sender)}
                      className="btn-ghost btn-sm btn-icon text-brand-600 hover:bg-brand-50"
                      aria-label={`Créer une règle pour ${sender.senderEmailShown || sender.senderName}`}
                      title="Créer une règle : toujours archiver les futurs emails de cet expéditeur"
                    >
                      <Bolt size={17} />
                    </button>
                  )}
                  <button
                    onClick={() => onApplyBulk(sender, "archive")}
                    className="btn-ghost btn-sm btn-icon"
                    aria-label={`Tout archiver de ${sender.senderEmailShown || sender.senderName}`}
                    title="Tout archiver (emails existants)"
                  >
                    <Archive size={17} />
                  </button>
                  <button
                    onClick={() => onApplyBulk(sender, "delete")}
                    className="btn-ghost btn-sm btn-icon text-danger-600 hover:bg-danger-50"
                    aria-label={`Tout supprimer de ${sender.senderEmailShown || sender.senderName}`}
                    title="Tout supprimer (emails existants)"
                  >
                    <Trash size={17} />
                  </button>
                </div>
              )}
            </div>
          );
        })
      )}
    </div>
  );
}
