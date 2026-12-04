import { toneFor } from "../../ui/avatar";
import { hotelTone, initials } from "../hotel/avatar";

// A sender's avatar in either theme: its colour from a seed (the address),
// and its letters from the name shown. One place, so the list, the Expéditeurs
// and the Abonnements tabs draw a sender alike.
export const avatarTone = (hotel, seed) =>
  hotel ? hotelTone(seed) : toneFor(seed);

export const avatarText = (hotel, name) =>
  hotel ? initials(name) : name[0]?.toUpperCase();
