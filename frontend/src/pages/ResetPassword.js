import React, { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { authService, apiError } from "../services/api";
import { useInstance } from "../contexts/InstanceContext";
import Spinner from "../ui/Spinner";
import { Logo } from "../ui/icons";

// The forgotten password, in one page for both of its steps. Without a token
// it asks for the address and sends the link; with ?jeton= (the link the mail
// carries) it asks for the new password. The first answer is the same for
// every address on purpose (the server says nothing of who has an account),
// so the page says "if an account exists" and nothing more.
export default function ResetPassword() {
  const [params] = useSearchParams();
  // Read once, then taken out of the address bar: the token opens the account
  // for 30 minutes, and an address lingers in the history, in a screenshot,
  // in whatever records the pages a browser visits.
  const [token] = useState(() => params.get("jeton") || "");
  useEffect(() => {
    if (token && window.location.search) {
      window.history.replaceState(window.history.state, "", window.location.pathname);
    }
  }, [token]);
  const { passwordReset, loading } = useInstance();

  return (
    <div className="min-h-screen bg-surface px-4 py-12">
      <div className="mx-auto max-w-md">
        <Link to="/" className="mb-8 inline-flex items-center gap-2 text-ink-900">
          <Logo size={28} /> <span className="font-semibold">Mailsorter</span>
        </Link>
        <div className="card p-7">
          {loading ? (
            <Spinner size={20} />
          ) : !passwordReset ? (
            <Unavailable />
          ) : token ? (
            <ChooseNewPassword token={token} />
          ) : (
            <AskForLink />
          )}
        </div>
      </div>
    </div>
  );
}

function Unavailable() {
  return (
    <>
      <h1 className="text-xl font-semibold text-ink-900">Mot de passe oublié</h1>
      <p className="mt-3 text-sm text-ink-700">
        Cette instance n'envoie pas de mails de réinitialisation. Contactez la
        personne qui l'administre.
      </p>
      <Link to="/" className="btn-secondary mt-6 w-full">
        Retour à l'accueil
      </Link>
    </>
  );
}

function AskForLink() {
  const [email, setEmail] = useState("");
  const [busy, setBusy] = useState(false);
  const [sent, setSent] = useState(false);
  const [error, setError] = useState("");

  const submit = async (e) => {
    e.preventDefault();
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await authService.forgotPassword(email.trim());
      setSent(true);
    } catch (err) {
      setError(apiError(err, "La demande n'a pas pu partir. Réessayez dans un instant."));
    } finally {
      setBusy(false);
    }
  };

  if (sent) {
    return (
      <>
        <h1 className="text-xl font-semibold text-ink-900">Regardez vos mails</h1>
        <p className="mt-3 text-sm text-ink-700">
          Si un compte existe pour {email.trim()}, un lien vient de partir. Il
          est valable 30 minutes et ne sert qu'une fois.
        </p>
        <Link to="/" className="btn-secondary mt-6 w-full">
          Retour à l'accueil
        </Link>
      </>
    );
  }

  return (
    <form onSubmit={submit}>
      <h1 className="text-xl font-semibold text-ink-900">Mot de passe oublié</h1>
      <p className="mt-2 text-sm text-ink-700">
        Indiquez l'adresse de votre compte : nous y envoyons un lien pour choisir
        un nouveau mot de passe.
      </p>
      <label htmlFor="reset-email" className="mt-5 block text-xs font-bold text-ink-700">
        Adresse email
      </label>
      <input
        id="reset-email"
        type="email"
        required
        autoComplete="email"
        value={email}
        onChange={(e) => setEmail(e.target.value)}
        placeholder="vous@exemple.fr"
        className="input mt-1 w-full text-sm"
      />
      {error && (
        <p className="mt-3 text-sm text-danger-700" role="alert">
          {error}
        </p>
      )}
      <button type="submit" disabled={busy} className="btn-primary mt-5 w-full">
        {busy ? <Spinner size={18} className="text-white" /> : "Recevoir un lien"}
      </button>
    </form>
  );
}

function ChooseNewPassword({ token }) {
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);
  const [done, setDone] = useState(false);
  const [error, setError] = useState("");

  const submit = async (e) => {
    e.preventDefault();
    if (busy) return;
    if (password !== confirm) {
      setError("Les deux mots de passe ne sont pas identiques.");
      return;
    }
    setBusy(true);
    setError("");
    try {
      await authService.resetPassword(token, password);
      setDone(true);
    } catch (err) {
      setError(apiError(err, "Le mot de passe n'a pas pu être changé. Réessayez dans un instant."));
    } finally {
      setBusy(false);
    }
  };

  if (done) {
    return (
      <>
        <h1 className="text-xl font-semibold text-ink-900">Mot de passe changé</h1>
        <p className="mt-3 text-sm text-ink-700">
          Connectez-vous avec votre nouveau mot de passe. Les sessions ouvertes
          avant ce changement sont fermées.
        </p>
        <Link to="/" className="btn-primary mt-6 w-full">
          Se connecter
        </Link>
      </>
    );
  }

  return (
    <form onSubmit={submit}>
      <h1 className="text-xl font-semibold text-ink-900">Nouveau mot de passe</h1>
      <label htmlFor="reset-password" className="mt-5 block text-xs font-bold text-ink-700">
        Nouveau mot de passe
      </label>
      <input
        id="reset-password"
        type="password"
        required
        minLength={8}
        autoComplete="new-password"
        value={password}
        onChange={(e) => setPassword(e.target.value)}
        placeholder="8 caractères minimum"
        className="input mt-1 w-full text-sm"
      />
      <label htmlFor="reset-confirm" className="mt-4 block text-xs font-bold text-ink-700">
        Le même, une seconde fois
      </label>
      <input
        id="reset-confirm"
        type="password"
        required
        minLength={8}
        autoComplete="new-password"
        value={confirm}
        onChange={(e) => setConfirm(e.target.value)}
        className="input mt-1 w-full text-sm"
      />
      {error && (
        <p className="mt-3 text-sm text-danger-700" role="alert">
          {error}
        </p>
      )}
      <button type="submit" disabled={busy} className="btn-primary mt-5 w-full">
        {busy ? <Spinner size={18} className="text-white" /> : "Changer le mot de passe"}
      </button>
    </form>
  );
}
