import React, { useMemo } from "react";
import { EmptyState } from "../../ui/primitives";
import { cn } from "../../ui/cn";
import AddressLine from "../../ui/AddressLine";
import Spinner from "../../ui/Spinner";
import { useHotel } from "../../ui/hotel/HotelTheme";
import { avatarText, avatarTone } from "./senderAvatar";
import { Archive, BellOff, Bolt, Check } from "../../ui/icons";

// The "Abonnements" tab of the inbox: the lists that write to the person, and
// unsubscribing from one (with or without archiving its past mail). Drawn
// from props only: the unsubscribe is the inbox's, which marks the row and
// settles the AI's plan.
export default function SubscriptionsView({
  subscriptions,
  unsubscribing,
  onUnsubscribe,
}) {
  const hotel = useHotel();
  const activeSubs = useMemo(
    () => subscriptions.filter((s) => !s.unsubscribed),
    [subscriptions],
  );
  return (
    <div className="space-y-3">
      {subscriptions.length === 0 ? (
        <div className="card">
          <EmptyState
            Icon={BellOff}
            tone="caution"
            scene={{ prop: "dnd", color: "#7A2E3B" }}
            title="Aucun abonnement détecté"
            description="Synchronisez votre boîte : Mailsorter repère vos newsletters et listes de diffusion pour un désabonnement en un clic."
          />
        </div>
      ) : (
        <>
          <div className="card flex items-center gap-3 bg-caution-50 p-4">
            <span className="flex h-10 w-10 shrink-0 items-center justify-center rounded-xl bg-caution-100 text-caution-700">
              <BellOff size={20} />
            </span>
            <p className="text-sm text-ink-700">
              <span className="font-bold text-ink-900">
                {activeSubs.length} newsletter
                {activeSubs.length > 1 ? "s" : ""}
              </span>{" "}
              encombrent votre boîte. Coupez le robinet, et archivez le passé
              d'un seul geste.
            </p>
          </div>
          {subscriptions.map((sub) => {
            // A sender whose address does not read (senderEmail "") is
            // keyed by its mail: two of them are not one row.
            const subKey = sub.senderEmail || sub.sampleMessageId;
            const busy = unsubscribing === subKey;
            return (
              <div
                key={subKey}
                className={cn(
                  "card flex flex-wrap items-center gap-3 p-4",
                  sub.unsubscribed && "opacity-60",
                )}
              >
                <span
                  className={cn(
                    "flex h-11 w-11 shrink-0 items-center justify-center rounded-full text-sm font-bold text-white",
                    avatarTone(hotel, sub.senderEmail),
                  )}
                  aria-hidden
                >
                  {avatarText(hotel, sub.senderName || sub.senderEmailShown)}
                </span>
                <div className="min-w-0 flex-1">
                  {sub.senderNameIsAddress || !sub.senderName ? (
                    <AddressLine
                      value={sub.senderName || sub.senderEmailShown}
                      className="font-semibold text-ink-900"
                    />
                  ) : (
                    <div className="truncate font-semibold text-ink-900">
                      {sub.senderName}
                    </div>
                  )}
                  {sub.senderEmailShown && (
                    <AddressLine
                      value={sub.senderEmailShown}
                      className="text-xs text-muted"
                    />
                  )}
                </div>
                <span className="chip bg-ink-100 text-ink-700">
                  {sub.emailCount} email{sub.emailCount > 1 ? "s" : ""}
                </span>
                {sub.oneClick && !sub.unsubscribed && (
                  <span
                    className="chip bg-positive-100 text-positive-700"
                    title="Désabonnement instantané supporté"
                  >
                    <Bolt size={13} /> 1-clic
                  </span>
                )}
                {sub.unsubscribed ? (
                  <span className="chip bg-positive-100 text-positive-700">
                    <Check size={13} /> Désabonné
                  </span>
                ) : sub.senderUnreadable ? null : (
                  <div className="flex items-center gap-1.5">
                    <button
                      onClick={() =>
                        onUnsubscribe({
                          messageId: sub.sampleMessageId,
                          key: subKey,
                        })
                      }
                      disabled={busy}
                      className="btn-secondary btn-sm"
                    >
                      {busy ? <Spinner size={16} /> : <BellOff size={16} />} Se
                      désabonner
                    </button>
                    <button
                      onClick={() =>
                        onUnsubscribe({
                          messageId: sub.sampleMessageId,
                          alsoArchive: true,
                          key: subKey,
                        })
                      }
                      disabled={busy}
                      className="btn-ghost btn-sm btn-icon"
                      aria-label={`Se désabonner et archiver tous les emails de ${sub.senderEmailShown || sub.senderName}`}
                      title="Se désabonner et archiver tous les emails de cet expéditeur"
                    >
                      <Archive size={17} />
                    </button>
                  </div>
                )}
              </div>
            );
          })}
        </>
      )}
    </div>
  );
}
