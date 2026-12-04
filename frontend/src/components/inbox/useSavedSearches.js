import { useCallback, useEffect, useState } from "react";
import { searchService, apiError } from "../../services/api";
import { useToast } from "../../ui/Toast";
import { track } from "../../lib/analytics";

// The person's saved searches, shown after the inbox's own quick filters. A
// query worked out once ("in:inbox from:linkedin.com older_than:7d") was
// usable exactly once: the box kept the language, not the result.
export default function useSavedSearches() {
  const toast = useToast();
  const [savedSearches, setSavedSearches] = useState([]);

  const load = useCallback(() => {
    searchService
      .list()
      .then(({ data }) => setSavedSearches(data.searches || []))
      // Silencieux : les filtres intégrés restent là, la page fonctionne sans.
      .catch(() => {});
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const isSaved = (query) => savedSearches.some((s) => s.query === query);

  // Counted when one is run. Fire-and-forget: the counter only orders the
  // bar, and a failed increment must never cost the user their search.
  const markUsed = (saved) => {
    track("saved_search_used");
    searchService.markUsed(saved.id).catch(() => {});
  };

  // Reports whether it was saved: the dialog stays open on a failure, so the
  // name need not be typed again.
  const save = async (name, query) => {
    try {
      const { data } = await searchService.save(name, query);
      setSavedSearches((prev) => [
        data,
        ...prev.filter((s) => s.id !== data.id),
      ]);
      track("saved_search_created");
      toast.success(`« ${data.name} » ajoutée à vos filtres.`);
      return true;
    } catch (err) {
      toast.error(apiError(err, "La recherche n'a pas pu être enregistrée."));
      return false;
    }
  };

  const remove = async (saved) => {
    // Optimiste : c'est un raccourci, pas une donnée. Le rétablir coûte un clic.
    setSavedSearches((prev) => prev.filter((s) => s.id !== saved.id));
    try {
      await searchService.remove(saved.id);
    } catch (err) {
      toast.error(apiError(err, "Suppression impossible."));
      load();
    }
  };

  return { savedSearches, isSaved, markUsed, save, remove };
}
