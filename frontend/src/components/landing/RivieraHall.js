import React from "react";
import { useInstance } from "../../contexts/InstanceContext";
import Riviera from "../../ui/hotel/Riviera";
import {
  ChevronRight,
  ChevronDown,
  Check,
  Sparkles,
  Mail,
} from "../../ui/icons";
import SignupCard from "./SignupCard";
import { formatCount } from "./useUnreadCounter";
import { scrollToId } from "./scroll";

export default function RivieraHall({
  auth,
  count,
  isConfigured,
  night,
  onStart,
}) {
  const { selfHosted } = useInstance();
  return (
    <section id="hall" data-floor="" className="rv-hall">
      <div className="hl-wrap rv-intro">
        <div className="rv-lead">
          <p className="rv-kicker">Assistant de tri par IA</p>
          <h1>
            Votre boîte mail,
            <br />
            <em>au calme.</em>
          </h1>
          <p className="rv-copy">
            Mailsorter repère les messages à classer, archiver ou supprimer.
            Vous validez chaque proposition à votre rythme.
          </p>
          <div className="rv-actions">
            <button type="button" className="rv-start" onClick={onStart}>
              Commencer gratuitement <ChevronRight size={18} />
            </button>
            <button
              type="button"
              className="rv-demo"
              onClick={() => scrollToId("fonctionnement")}
            >
              Voir la démo <ChevronDown size={16} />
            </button>
          </div>
          <p className="rv-fine">
            {selfHosted
              ? "Sans limite de tris sur votre instance."
              : "200 tris offerts par mois · Sans carte bancaire"}
          </p>
        </div>
        <Riviera night={night} className="rv-poster" />
      </div>
      <div className="rv-band">
        <ul className="hl-wrap rv-steps">
          <li>
            <Mail size={29} />
            <div>
              <strong>Lecture limitée</strong>Expéditeur, objet et 200
              caractères au maximum.
            </div>
          </li>
          <li>
            <Sparkles size={29} />
            <div>
              <strong>Tri proposé</strong>L'IA suggère une action pour chaque
              message.
            </div>
          </li>
          <li>
            <Check size={29} />
            <div>
              <strong>Vous décidez</strong>Vous pouvez valider ou ignorer la
              proposition.
            </div>
          </li>
        </ul>
      </div>
      <div className="hl-wrap rv-access">
        <div>
          <p className="rv-kicker">À la réception</p>
          <h2 className="hl-fh__title">
            <span className="hl-count">{formatCount(count)}</span> non lus ?
            <br />
            <em>Un mail à la fois.</em>
          </h2>
          <p className="rv-copy">
            Connectez votre boîte pour commencer le tri. Vous préférez essayer
            d'abord ? La démo ci-dessous utilise des messages fictifs.
          </p>
        </div>
        <SignupCard auth={auth} isConfigured={isConfigured} />
      </div>
    </section>
  );
}
