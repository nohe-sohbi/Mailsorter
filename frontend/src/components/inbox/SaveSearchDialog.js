import React, { useRef, useState } from "react";
import Modal from "../../ui/Modal";
import Spinner from "../../ui/Spinner";
import { Star } from "../../ui/icons";

// "Enregistrer cette recherche": names a query typed in the inbox's search box
// so it joins the quick filters.

// Mirrors internal/search.SuggestName: the save dialog opens on the query's
// most specific term rather than an empty field, because naming a filter is the
// step people abandon.
export function suggestSearchName(query = "") {
  const tokens = query.match(/(?:[^\s"]+|"[^"]*")+/g) || [];
  let fallback = "";
  for (const token of tokens) {
    const colon = token.indexOf(":");
    const value =
      colon > 0 && colon < token.length - 1
        ? token.slice(colon + 1).replace(/^["']|["']$/g, "")
        : token;
    if (token.toLowerCase().startsWith("in:")) {
      if (!fallback) fallback = value;
      continue;
    }
    return value;
  }
  return fallback || query.trim();
}

export default function SaveSearchDialog({ query, onCancel, onSave }) {
  const [name, setName] = useState(() => suggestSearchName(query));
  const [saving, setSaving] = useState(false);
  const inputRef = useRef(null);

  const submit = async (e) => {
    e.preventDefault();
    if (!name.trim() || saving) return;
    setSaving(true);
    const ok = await onSave(name.trim(), query);
    // Keep the dialog open on failure: the message says what to fix, and the
    // user should not have to retype the name to try again.
    if (!ok) setSaving(false);
  };

  return (
    <Modal
      open
      onClose={onCancel}
      title="Enregistrer cette recherche"
      description="Elle rejoindra vos filtres, à un clic."
      initialFocusRef={inputRef}
    >
      <form onSubmit={submit}>
        <label
          htmlFor="saved-search-name"
          className="block text-sm font-bold text-ink-900"
        >
          Nom
        </label>
        <input
          ref={inputRef}
          id="saved-search-name"
          className="input mt-1.5"
          value={name}
          maxLength={60}
          onChange={(e) => setName(e.target.value)}
          placeholder="Ex. Recrutement"
        />
        <p className="mt-2 text-xs text-muted">
          Requête : <span className="font-mono text-ink-700">{query}</span>
        </p>
        <div className="mt-5 flex justify-end gap-2">
          <button type="button" onClick={onCancel} className="btn-secondary">
            Annuler
          </button>
          <button
            type="submit"
            disabled={saving || !name.trim()}
            className="btn-primary"
          >
            {saving ? <Spinner size={16} /> : <Star size={16} />} Enregistrer
          </button>
        </div>
      </form>
    </Modal>
  );
}
