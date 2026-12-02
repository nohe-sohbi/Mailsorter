import React, { useEffect, useRef, useState } from "react";
import { labelService } from "../../services/api";
import Modal from "../../ui/Modal";
import { Tag } from "../../ui/icons";

// LabelPicker offers the user's real Gmail labels while still allowing a new
// one: /api/labels existed and was never called, so labelling meant typing a
// name blind and hoping it matched. Over IMAP (`folders`) the same route lists
// the mailbox's own folders, and a label is a folder: the words say so.
export default function LabelPicker({
  open,
  count,
  folders = false,
  onClose,
  onPick,
}) {
  const [labels, setLabels] = useState(null);
  const [value, setValue] = useState("");
  const inputRef = useRef(null);

  useEffect(() => {
    if (!open) return;
    setValue("");
    labelService
      .list()
      .then(({ data }) =>
        setLabels(
          (data || [])
            .filter((l) => l?.type === "user" && l?.name)
            .map((l) => l.name)
            .sort((a, b) => a.localeCompare(b, "fr")),
        ),
      )
      .catch(() => setLabels([]));
  }, [open]);

  const trimmed = value.trim();
  const isNew =
    trimmed &&
    labels &&
    !labels.some((l) => l.toLowerCase() === trimmed.toLowerCase());

  return (
    <Modal
      open={open}
      onClose={onClose}
      title={folders ? "Classer la sélection" : "Étiqueter la sélection"}
      description={
        folders
          ? `${count} email${count > 1 ? "s" : ""} ${count > 1 ? "iront" : "ira"} dans ce dossier.`
          : `${count} email${count > 1 ? "s" : ""} recevront ce libellé.`
      }
      size="sm"
      initialFocusRef={inputRef}
      footer={
        <>
          <button onClick={onClose} className="btn-secondary w-full sm:w-auto">
            Annuler
          </button>
          <button
            onClick={() => onPick(trimmed)}
            disabled={!trimmed}
            className="btn-primary w-full sm:w-auto"
          >
            <Tag size={16} /> {folders ? "Classer" : "Étiqueter"}
          </button>
        </>
      }
    >
      <label className="block">
        <span className="mb-1.5 block text-sm font-semibold text-ink-700">
          {folders ? "Dossier" : "Libellé"}
        </span>
        <input
          ref={inputRef}
          list="mailsorter-labels"
          className="input"
          value={value}
          onChange={(e) => setValue(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && trimmed) onPick(trimmed);
          }}
          placeholder={
            labels === null ? "Chargement..." : "Choisir ou créer..."
          }
          autoComplete="off"
        />
        <datalist id="mailsorter-labels">
          {(labels || []).map((l) => (
            <option key={l} value={l} />
          ))}
        </datalist>
      </label>
      {isNew && (
        <p className="mt-2 text-xs text-muted">
          <span className="font-semibold text-caution-700">
            {folders ? "Nouveau dossier" : "Nouveau libellé"}
          </span>{" "}
          : « {trimmed} » sera créé dans votre boîte.
        </p>
      )}
      {labels && labels.length > 0 && (
        <div className="mt-4 flex flex-wrap gap-1.5">
          {labels.slice(0, 8).map((l) => (
            <button
              key={l}
              onClick={() => setValue(l)}
              className="chip bg-ink-100 text-ink-700 hover:bg-ink-200"
            >
              <Tag size={12} /> {l}
            </button>
          ))}
        </div>
      )}
    </Modal>
  );
}
