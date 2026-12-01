import React, { useEffect, useMemo, useState } from "react";
import { useNavigate, useSearchParams, Link } from "react-router-dom";
import {
  mailboxService,
  configService,
  authService,
  apiError,
} from "../services/api";
import { useToast } from "../ui/Toast";
import { useConfirm } from "../ui/Confirm";
import { useInstance } from "../contexts/InstanceContext";
import { track } from "../lib/analytics";
import {
  detectProvider,
  ProviderBriefing,
} from "../components/MailboxBriefing";
import {
  Shield,
  Refresh,
  Trash,
  Check,
  Google,
  Sparkles,
  Inbox,
} from "../ui/icons";
import Spinner from "../ui/Spinner";
import { useHotel } from "../ui/hotel/HotelTheme";
import KeyTag from "../ui/hotel/KeyTag";
import PageHead from "../components/hotel/PageHead";
import {
  canConnectByPassword,
  imapLegend,
  joinFr,
} from "../components/landing/features";
import { useEmails } from "../contexts/EmailContext";

const TILTS = [-3, 2, -1, 3, -2, 2, -3, 1];

// A brass key, the badge of a screen that hands Mailsorter the key to a box.
function KeyGlyph() {
  return (
    <span className="hd-floor" aria-hidden="true">
      <svg
        width="26"
        height="26"
        viewBox="0 0 26 26"
        fill="none"
        stroke="#2B1B1E"
        strokeWidth="1.6"
        strokeLinecap="round"
      >
        <circle cx="8" cy="13" r="4.5" fill="#FBF1E4" />
        <path d="M12.5 13h10M19 13v4M22.5 13v3" />
      </svg>
    </span>
  );
}

// The key board of the landing, small: the catalog the server returned, a key
// per provider, muted when the address-and-password form beside it cannot
// connect it yet (the one rule, canConnectRoute in landing/features.js).
function HotelKeyBoard({ providers }) {
  return (
    <div className="hd-keys-card animate-fade-up">
      <h3 className="hd-keys-card__t">Les boîtes qu'on branche ici.</h3>
      <p>
        Saisissez l'adresse : Mailsorter reconnaît le fournisseur, vous dit s'il
        se branche ici et ce qu'il faut savoir avant de créer le mot de passe
        d'application.
      </p>
      {providers.length > 0 && (
        <div className="hd-keys">
          {providers.map((p, i) => {
            const soon = !canConnectByPassword(p);
            return (
              <KeyTag
                key={p.key}
                name={p.name}
                note={soon ? "bientôt" : "IMAP"}
                soon={soon}
                tilt={TILTS[i % TILTS.length]}
              />
            );
          })}
        </div>
      )}
    </div>
  );
}

// What the connect screen says when connecting, or saving a new password,
// failed: the server's sentence, the same one every screen shows for the case
// (a password refused, a mailbox that did not answer, an address with no IMAP
// route), written once, server-side. A body too large (413, which a proxy may
// answer in HTML) and a malformed one (400) get a French sentence of their
// own if the server's is missing.
function connectFailure(err, fallback) {
  const status = err?.response?.status;
  if (status === 413) return "Mot de passe trop long.";
  if (status === 400)
    return apiError(
      err,
      "Saisissez l'adresse de la boîte et son mot de passe d'application.",
    );
  return apiError(err, fallback);
}

// "Changer le mot de passe d'application": the mailbox stays as it is, only
// its password changes, proved by the server before it is stored (PUT
// /api/mailbox/password). `refused` is the way here from "Mettre à jour",
// after the provider refused the password on file: the form is open, and
// says why.
function ChangePassword({ mailbox, providers, refused, onSaved }) {
  const toast = useToast();
  const [open, setOpen] = useState(refused);
  const [password, setPassword] = useState("");
  const [saving, setSaving] = useState(false);
  const provider = useMemo(
    () => detectProvider(providers, mailbox.username),
    [providers, mailbox.username],
  );

  const handleSave = async (e) => {
    e.preventDefault();
    if (!password) return;
    setSaving(true);
    try {
      const { data } = await mailboxService.changePassword(password);
      setPassword("");
      setOpen(false);
      track("mailbox_password_changed");
      toast.success("Mot de passe mis à jour.");
      onSaved(data);
    } catch (err) {
      toast.error(
        connectFailure(err, "Le mot de passe n'a pas pu être mis à jour."),
      );
    } finally {
      setSaving(false);
    }
  };

  if (!open) {
    return (
      <button
        type="button"
        onClick={() => setOpen(true)}
        className="btn-secondary"
      >
        <Refresh size={16} /> Changer le mot de passe d'application
      </button>
    );
  }

  return (
    <div className="mt-6 grid w-full gap-6 lg:grid-cols-[1.1fr_0.9fr]">
      <form
        onSubmit={handleSave}
        className="rounded-2xl border border-hairline/70 p-6"
      >
        {refused && (
          <p className="mb-4 rounded-xl bg-caution-50 p-3 text-sm leading-relaxed text-caution-700">
            Votre fournisseur a refusé le mot de passe d'application enregistré.
            Collez-en un nouveau.
          </p>
        )}
        <label
          htmlFor="mailbox-new-password"
          className="block text-xs font-bold text-ink-700"
        >
          Nouveau mot de passe d'application
        </label>
        <input
          id="mailbox-new-password"
          type="password"
          required
          autoComplete="new-password"
          className="input mt-1.5 w-full text-sm"
          placeholder="xxxx xxxx xxxx xxxx"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
          disabled={saving}
        />
        <p className="mt-2 text-xs leading-relaxed text-muted">
          Mailsorter l'essaie sur votre boîte avant de l'enregistrer. La boîte,
          son historique et ce qu'on peut encore annuler restent tels quels.
        </p>
        <div className="mt-4 flex flex-wrap gap-3">
          <button
            type="submit"
            disabled={saving || !password}
            className="btn-primary"
          >
            {saving ? <Spinner size={16} /> : <Check size={16} />} Enregistrer
          </button>
          <button
            type="button"
            onClick={() => setOpen(false)}
            disabled={saving}
            className="btn-ghost"
          >
            Annuler
          </button>
        </div>
      </form>
      {provider && <ProviderBriefing provider={provider} />}
    </div>
  );
}

function ConnectedMailbox({
  mailbox,
  providers,
  refused,
  onPasswordSaved,
  onDisconnect,
  disconnecting,
}) {
  const isGmail =
    mailbox.transport === "gmail" || mailbox.provider === "google";
  const isImap = mailbox.transport === "imap";

  return (
    <div className="card animate-fade-up p-8">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-3">
          <span className="flex h-10 w-10 items-center justify-center rounded-xl bg-positive-50 text-positive-600">
            <Check size={20} />
          </span>
          <div>
            <h2 className="text-lg font-bold text-ink-900">
              {isGmail
                ? "Boîte Gmail connectée"
                : "Boîte mail connectée (IMAP)"}
            </h2>
            <p className="text-xs text-muted">
              {isGmail
                ? "Authentifiée via Google OAuth sécurisé"
                : "Branchée en IMAP"}
            </p>
          </div>
        </div>
        <span className="chip bg-positive-50 text-positive-700">Active</span>
      </div>

      <dl className="mt-6 grid gap-3 sm:grid-cols-2">
        <div className="rounded-xl border border-hairline/70 bg-ink-50/60 px-4 py-3">
          <dt className="text-xs font-bold uppercase tracking-wider text-ink-500">
            Adresse de la boîte
          </dt>
          <dd className="mt-1 break-all font-mono text-sm text-ink-800">
            {mailbox.username}
          </dd>
        </div>
        <div className="rounded-xl border border-hairline/70 bg-ink-50/60 px-4 py-3">
          <dt className="text-xs font-bold uppercase tracking-wider text-ink-500">
            Protocole de tri
          </dt>
          <dd className="mt-1 break-all font-mono text-sm text-ink-800">
            {isGmail
              ? "Google API (OAuth 2.0)"
              : `${mailbox.host}:${mailbox.port} (IMAP)`}
          </dd>
        </div>
      </dl>

      {isImap && (
        <p className="mt-4 text-sm leading-relaxed text-muted">
          {imapLegend()}
        </p>
      )}

      <div className="mt-6 flex flex-wrap items-center gap-3">
        <Link to="/inbox" className="btn-primary">
          <Inbox size={16} /> Accéder à ma boîte
        </Link>
        {isImap && !refused && (
          <ChangePassword
            mailbox={mailbox}
            providers={providers}
            refused={false}
            onSaved={onPasswordSaved}
          />
        )}
        <button
          onClick={onDisconnect}
          disabled={disconnecting}
          className="btn-danger"
        >
          {disconnecting ? <Spinner size={16} /> : <Trash size={16} />}{" "}
          Déconnecter cette boîte
        </button>
      </div>

      {isImap && refused && (
        <ChangePassword
          mailbox={mailbox}
          providers={providers}
          refused
          onSaved={onPasswordSaved}
        />
      )}

      <p className="mt-3 text-xs leading-relaxed text-muted">
        Déconnecter efface l'accès de Mailsorter à cette boîte sans toucher à
        vos emails ni à votre compte Mailsorter.
      </p>
    </div>
  );
}

function Connect() {
  const toast = useToast();
  const hotel = useHotel();
  const confirm = useConfirm();
  const navigate = useNavigate();
  // ?motdepasse=1: "Mettre à jour" after the provider refused the password on
  // file, which opens the new password form at once.
  const [params, setParams] = useSearchParams();
  const passwordRefused = params.get("motdepasse") === "1";
  const { isConfigured } = useInstance();
  // The shared answer to "which mailbox is this", refreshed after a connect or
  // a disconnect so every screen hides or shows the Gmail-only controls again.
  const { loadMailbox } = useEmails();

  const [loading, setLoading] = useState(true);
  const [mailbox, setMailbox] = useState(null);
  const [providers, setProviders] = useState([]);
  const [address, setAddress] = useState("");
  const [password, setPassword] = useState("");
  const [connecting, setConnecting] = useState(false);
  const [disconnecting, setDisconnecting] = useState(false);
  const [googleBusy, setGoogleBusy] = useState(false);

  useEffect(() => {
    let cancelled = false;
    Promise.allSettled([
      mailboxService.get(),
      configService.getProviders(),
    ]).then(([box, cat]) => {
      if (cancelled) return;
      if (box.status === "fulfilled") {
        const mb = box.value.data.mailbox || null;
        setMailbox(mb);
        if (mb) {
          localStorage.setItem("hasMailbox", "true");
        } else {
          localStorage.removeItem("hasMailbox");
        }
      }
      if (cat.status === "fulfilled")
        setProviders(cat.value.data.providers || []);
      setLoading(false);
    });
    return () => {
      cancelled = true;
    };
  }, []);

  const detected = useMemo(
    () => detectProvider(providers, address),
    [providers, address],
  );
  // The examples under the form's title are the providers it can connect,
  // read from the catalog: a name written here by hand promised Outlook, which
  // goes through an API Mailsorter does not use yet.
  const examples = useMemo(
    () =>
      providers
        .filter((p) => p.key !== "imap" && canConnectByPassword(p))
        .map((p) => p.name),
    [providers],
  );

  const handleConnectGmail = async () => {
    setGoogleBusy(true);
    try {
      const response = await authService.getAuthUrl();
      track("connect_gmail_start");
      window.location.href = response.data.authUrl;
    } catch (err) {
      toast.error("Impossible d'initialiser la connexion Google. Réessayez.");
      setGoogleBusy(false);
    }
  };

  const handleConnectIMAP = async (e) => {
    e.preventDefault();
    if (!address.trim() || !password) return;
    setConnecting(true);
    try {
      const { data } = await mailboxService.connect(address.trim(), password);
      setMailbox(data);
      localStorage.setItem("hasMailbox", "true");
      loadMailbox({ force: true });
      setPassword("");
      setAddress("");
      track("mailbox_connected", { provider: data.provider });
      toast.success("Boîte branchée ! Redirection vers votre boîte...");
      setTimeout(() => navigate("/inbox"), 800);
    } catch (err) {
      const status = err.response?.status;
      track("mailbox_connect_failed", { status: status || 0 });
      toast.error(
        connectFailure(err, "La connexion n'a pas pu être enregistrée."),
      );
    } finally {
      setConnecting(false);
    }
  };

  const handleDisconnect = async () => {
    // Over IMAP a mail is named by a number the next mailbox gives to its own
    // mails: what Mailsorter kept of this one goes, and its history is final.
    const message =
      mailbox?.transport === "imap"
        ? "L'accès de Mailsorter à cette boîte sera retiré. Les suggestions de tri en attente seront effacées, les reports en cours seront annulés (leurs mails restent dans le dossier « Plus tard » de la boîte), et les actions de l'historique ne pourront plus être annulées. Vos règles, protections et historique Mailsorter restent conservés."
        : "L'accès de Mailsorter à cette boîte sera retiré. Vos règles, protections et historique Mailsorter restent conservés.";
    const confirmed = await confirm({
      title: "Déconnecter cette boîte ?",
      message,
      confirmLabel: "Déconnecter",
      danger: true,
    });
    if (!confirmed) return;

    setDisconnecting(true);
    try {
      await mailboxService.disconnect();
      setMailbox(null);
      localStorage.removeItem("hasMailbox");
      loadMailbox({ force: true });
      track("mailbox_disconnected");
      toast.success("Boîte déconnectée.");
    } catch (err) {
      toast.error("La boîte n'a pas pu être déconnectée.");
    } finally {
      setDisconnecting(false);
    }
  };

  if (loading) {
    return (
      <div className="mx-auto flex max-w-3xl items-center gap-3 px-4 py-16 text-muted sm:px-6">
        <Spinner size={18} className="text-brand-600" />
        <span className="text-sm font-medium">
          Chargement de votre configuration...
        </span>
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-4xl px-4 py-10 sm:px-6">
      {hotel ? (
        <PageHead
          badge={<KeyGlyph />}
          title="La boîte à trier"
          sub="Choisissez l'adresse que Mailsorter doit ranger. Vos e-mails restent chez votre fournisseur : il les lit, propose, et vous validez."
        />
      ) : (
        <div className="mb-8">
          <span className="chip mb-3 bg-brand-50 text-brand-700">
            <Sparkles size={14} /> Étape 2 sur 2
          </span>
          <h1 className="font-display text-2xl font-extrabold tracking-tight text-ink-900 sm:text-3xl">
            Définir la boîte mail à ranger
          </h1>
          <p className="mt-2 max-w-2xl text-sm leading-relaxed text-muted">
            Choisissez l'adresse email sur laquelle Mailsorter doit opérer le
            tri. Vos emails restent hébergés chez votre fournisseur : Mailsorter
            les lit, propose un tri, et ne range rien sans votre accord.
          </p>
        </div>
      )}

      {mailbox ? (
        <ConnectedMailbox
          mailbox={mailbox}
          providers={providers}
          refused={passwordRefused}
          onPasswordSaved={(data) => {
            setMailbox(data);
            // The same mailbox, a new password: what the screens hold of it stays.
            loadMailbox({ force: true, sameMailbox: true });
            if (passwordRefused) setParams({}, { replace: true });
          }}
          onDisconnect={handleDisconnect}
          disconnecting={disconnecting}
        />
      ) : (
        <div className="space-y-6">
          {/* Option 1: Gmail (si configuré) */}
          {isConfigured && (
            <div className="card animate-fade-up p-7 transition-shadow hover:shadow-card">
              <div className="flex flex-col gap-4 sm:flex-row sm:items-center sm:justify-between">
                <div className="flex items-start gap-3.5">
                  <span className="flex h-11 w-11 shrink-0 items-center justify-center rounded-xl bg-ink-100 text-ink-700">
                    <Google size={24} />
                  </span>
                  <div>
                    <h2 className="text-base font-bold text-ink-900">
                      Connecter une boîte Gmail
                    </h2>
                    <p className="mt-1 text-xs leading-relaxed text-ink-600">
                      Connexion OAuth 2.0 sécurisée par Google. Aucun mot de
                      passe stocké, autorisation révocable à tout moment.
                    </p>
                  </div>
                </div>

                <button
                  type="button"
                  onClick={handleConnectGmail}
                  disabled={googleBusy || connecting}
                  className="btn-primary shrink-0 px-5 py-3 text-sm"
                >
                  {googleBusy ? (
                    <>
                      <Spinner size={18} className="text-white" /> Connexion...
                    </>
                  ) : (
                    <>
                      <Google size={18} /> Connecter avec Google
                    </>
                  )}
                </button>
              </div>
            </div>
          )}

          {isConfigured && (
            <div className="flex items-center gap-4">
              <span className="h-px flex-1 bg-hairline" />
              <span className="text-xs font-semibold uppercase tracking-wider text-ink-400">
                ou toute autre messagerie
              </span>
              <span className="h-px flex-1 bg-hairline" />
            </div>
          )}

          {/* Option 2: Boîte IMAP avec mot de passe d'application */}
          <div className="grid gap-6 lg:grid-cols-[1.1fr_0.9fr]">
            <form
              onSubmit={handleConnectIMAP}
              className="card animate-fade-up p-7"
            >
              <div className="mb-4">
                <h2 className="text-base font-bold text-ink-900">
                  Connecter une boîte IMAP
                </h2>
                {examples.length > 0 && (
                  <p className="mt-1 text-xs text-muted">{joinFr(examples)}.</p>
                )}
              </div>

              <label
                htmlFor="mailbox-address"
                className="block text-xs font-bold text-ink-700"
              >
                Adresse email de la boîte à ranger
              </label>
              <input
                id="mailbox-address"
                type="email"
                required
                autoComplete="email"
                className="input mt-1.5 w-full text-sm"
                placeholder="vous@exemple.fr"
                value={address}
                onChange={(e) => setAddress(e.target.value)}
                disabled={connecting}
              />

              <label
                htmlFor="mailbox-password"
                className="mt-4 block text-xs font-bold text-ink-700"
              >
                Mot de passe d'application
              </label>
              <input
                id="mailbox-password"
                type="password"
                required
                autoComplete="new-password"
                className="input mt-1.5 w-full text-sm"
                placeholder="xxxx xxxx xxxx xxxx"
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                disabled={connecting}
                aria-describedby="mailbox-password-help"
              />
              <p
                id="mailbox-password-help"
                className="mt-2 text-xs leading-relaxed text-muted"
              >
                Ce n'est pas le mot de passe habituel de votre messagerie. C'est
                un code spécifique généré dans l'espace sécurité de votre
                fournisseur, révocable sans affecter votre boîte.
              </p>

              <button
                type="submit"
                disabled={connecting || !address.trim() || !password}
                className="btn-primary mt-6 w-full py-3 text-sm"
              >
                {connecting ? (
                  <>
                    <Spinner size={18} /> Test et connexion en cours...
                  </>
                ) : (
                  <>
                    <Refresh size={18} /> Brancher cette boîte (IMAP)
                  </>
                )}
              </button>

              <p className="mt-4 flex items-center justify-center gap-2 text-xs text-muted">
                <Shield size={14} /> La connexion est vérifiée en temps réel
                avant d'être scellée (AES-256).
              </p>
            </form>

            {detected ? (
              <ProviderBriefing provider={detected} googleOn={isConfigured} />
            ) : hotel ? (
              <HotelKeyBoard providers={providers} />
            ) : (
              <div className="animate-fade-up rounded-2xl border border-hairline/70 bg-surface/60 p-6">
                <span className="chip mb-3 bg-brand-50 text-brand-700">
                  Aide fournisseur
                </span>
                <h3 className="text-sm font-bold text-ink-900">
                  Assistance en direct
                </h3>
                <p className="mt-2 text-xs leading-relaxed text-muted">
                  Saisissez l'adresse de votre messagerie : Mailsorter reconnaît
                  votre fournisseur, vous dit s'il se branche ici et ce qu'il
                  faut savoir avant d'obtenir votre mot de passe d'application.
                </p>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

export default Connect;
