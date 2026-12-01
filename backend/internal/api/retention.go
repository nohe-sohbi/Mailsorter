package api

// runRetentionSweep erases what each person chose not to keep past their
// retention setting. Not written yet: it exists so the acceptance harness can
// call it at the moment a scenario chooses, before its code does anything.
func (h *Handler) runRetentionSweep() {}
