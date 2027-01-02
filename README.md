<div align="center">

# Mailsorter

**L'IA trie votre boîte mail. Vous validez.**

Mailsorter lit l'expéditeur, l'objet et un court extrait de chaque email, propose de l'archiver, de le classer, de le supprimer ou de le garder, et n'agit qu'avec votre accord. Tout est noté, et tout ce qui est réversible s'annule d'un clic.

[Essayer le service géré](https://mailsorter.sohbi.dev) · [L'installer chez soi](#installation) · [Faire tourner l'IA en local](#ia-locale)

`Go` · `React` · `MongoDB` · IA locale (Ollama) ou Mistral, OpenAI, Anthropic · licence MIT

<img src="docs/assets/screens/landing.webp" alt="La page d'accueil de Mailsorter : un hôtel dessiné dont chaque étage est une catégorie d'emails, et le formulaire de création de compte" width="860">

</div>

## Pourquoi Mailsorter

- **Vous gardez la main.** Chaque proposition arrive avec un score de confiance et une raison, et attend votre feu vert. Rien ne bouge sans vous.
- **Vos emails restent chez vous.** Mailsorter s'installe sur votre machine, et l'IA peut y tourner aussi : avec [Ollama](https://ollama.com), aucun extrait ne sort de votre réseau.
- **L'IA ne sert qu'en dernier recours.** Vos règles trient les évidences sans elle, et le pilote automatique par expéditeur et le cache d'analyses passent avant chaque appel au modèle. Ils ne coûtent rien et ne comptent dans aucun quota.

## En images

<table>
  <tr>
    <td width="50%"><img src="docs/assets/screens/inbox.webp" alt="La boîte de réception et le tri proposé par l'IA, regroupé par expéditeur"><br><sub><b>Le tri proposé.</b> Une ligne par expéditeur et par verdict : supprimer les 3 promos, archiver les 3 newsletters, étiqueter les 2 colis.</sub></td>
    <td width="50%"><img src="docs/assets/screens/reader.webp" alt="Le lecteur ouvert sur un email, avec la proposition de l'IA et sa raison"><br><sub><b>Le lecteur.</b> La proposition de l'IA, sa raison, et le mail à côté de la liste.</sub></td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/assets/screens/rules.webp" alt="L'écran des règles avec l'aperçu de ce qu'elles feraient"><br><sub><b>Les règles.</b> Les évidences se trient sans IA, et l'aperçu montre ce qu'elles feraient sans rien toucher.</sub></td>
    <td width="50%"><img src="docs/assets/screens/history.webp" alt="L'historique des actions, chacune avec son bouton Annuler"><br><sub><b>L'historique.</b> Chaque action, d'où elle vient (règle, IA, report, à la main) et de quoi l'annuler.</sub></td>
  </tr>
  <tr>
    <td width="50%"><img src="docs/assets/screens/inbox-night.webp" alt="La boîte de réception en mode nuit"><br><sub><b>La nuit.</b> Le thème suit celui de votre système, ou se choisit d'un clic.</sub></td>
    <td width="50%"><img src="docs/assets/screens/landing-night.webp" alt="La page d'accueil en mode nuit"><br><sub><b>L'accueil</b>, de nuit.</sub></td>
  </tr>
</table>

<sub>Captures de décembre 2026, prises sur une boîte de démonstration.</sub>

<details>
<summary>Riviera, le nouveau thème en option (jour, nuit et mobile)</summary>

| Jour | Nuit |
| --- | --- |
| ![Accueil Riviera de jour](docs/assets/screens/riviera.png) | ![Accueil Riviera de nuit](docs/assets/screens/riviera-night.png) |

<img src="docs/assets/screens/riviera-mobile.png" width="300" alt="Accueil Riviera sur téléphone">

Ces captures utilisent des données fictives. Pour essayer le thème sur votre instance, ajoutez `?ui=riviera` à l'URL.

</details>

## Ce qu'elle fait

- **Trier.** L'IA propose une action par email : archiver, classer, supprimer ou garder. Les propositions sont regroupées par expéditeur : vous validez une ligne, un expéditeur entier, ou d'un seul geste tout ce dont l'IA est sûre.
- **Régler les évidences sans IA.** Des règles déterministes sur l'expéditeur, l'objet, l'extrait, le destinataire ou le corps (contient, égal, commence par, finit par, regex, leurs négations, plus vieux ou plus récent que N jours) déclenchent une ou plusieurs actions. Elles s'appliquent à la demande, après un aperçu, ou à chaque synchronisation si vous l'activez.
- **Couper le robinet.** Les newsletters sont repérées par leurs en-têtes `List-Unsubscribe` (RFC 2369 et 8058). Un clic vous désabonne, côté serveur quand l'expéditeur le permet, et archive tout ce qu'il vous a déjà envoyé.
- **Reporter.** Un email reporté quitte la boîte et revient tout seul, non lu, à l'heure choisie.
- **Tourner sans vous.** Synchronisation de fond au plus toutes les 30 minutes, pilote automatique par expéditeur, et un récap quotidien des sept derniers jours envoyé depuis votre propre boîte.
- **Ne rien casser.** Aucune passe automatique (IA, règle, pilote automatique, action groupée) n'archive ni ne supprime un expéditeur protégé, ni, sur une boîte IMAP, ne le classe dans un dossier. Export et suppression RGPD complets en un clic.

## Installation

Il faut Docker et Docker Compose. Pour l'IA, au choix : un modèle local avec Ollama (voir [IA locale](#ia-locale)), ou une clé [Mistral](https://console.mistral.ai/), OpenAI ou Anthropic.

**1. Récupérer le code**

```bash
git clone https://github.com/nohe-sohbi/Mailsorter.git
cd Mailsorter
cp .env.example .env
```

**2. Renseigner le `.env`**, au minimum :

```env
EDITION=self-hosted
ENCRYPTION_KEY=collez-ici-une-cle-aleatoire-de-32-caracteres-minimum

# L'IA, au choix : un modèle local (voir "IA locale")
OLLAMA_MODEL=qwen3.5:9b
# ou une clé Mistral
# MISTRAL_API_KEY=votre_cle_mistral
```

Générez une vraie clé, par exemple avec `openssl rand -base64 32`. **Le serveur refuse de démarrer sans clé, avec moins de 32 caractères, ou sur une valeur d'exemple.** Gardez-la : la changer plus tard déconnecte tout le monde et rend illisibles les identifiants stockés (jetons Google, mots de passe des boîtes, clés d'IA personnelles).

**3. Lancer**

```bash
make up
```

**4. Ouvrir [localhost:3000](http://localhost:3000)**, créer un compte (une adresse et un mot de passe de 8 caractères au moins), puis brancher sa boîte depuis l'écran Connecter.

| Surface     | Adresse                      |
| ----------- | ---------------------------- |
| Application | http://localhost:3000        |
| API         | http://localhost:8080        |
| Santé       | http://localhost:8080/health |

Bon à savoir :

- **Un port déjà pris ?** `FRONTEND_PORT=3300`, `BACKEND_PORT=8181` ou `MONGO_PORT` dans le `.env`. Ils ne déplacent que le côté hôte, et `make up` affiche les adresses réellement publiées.
- **`make up` et pas `docker compose up`.** `make up` empile `docker-compose.yml` et `compose.local.yml`, qui publie les ports. Le premier seul est celui du déploiement, derrière un proxy : il n'expose rien.
- **Trois habillages.** Grand Hôtel reste le thème par défaut. Ajoutez `?ui=riviera` à l'URL pour essayer la côte méditerranéenne, de jour comme de nuit, dans cet onglet. `?ui=hotel` et `?ui=classic` permettent de comparer, `?ui=default` rétablit le choix du serveur. Pour activer Riviera sur toute l'instance, définissez `UI_THEME=riviera` et redémarrez le backend. Le récapitulatif quotidien conserve le modèle Grand Hôtel pour Riviera.

## Brancher sa boîte

### Les fournisseurs

Le fournisseur est reconnu au domaine de l'adresse, et l'écran Connecter dit quel identifiant créer chez lui et ce qui peut bloquer la connexion. La connexion est essayée avant d'être enregistrée, et l'identifiant est stocké chiffré (AES-256-GCM) : aucune route ne le renvoie.

| Fournisseur | Adresses reconnues                     | L'identifiant à donner                                                                       | Édition       |
| ----------- | -------------------------------------- | -------------------------------------------------------------------------------------------- | ------------- |
| Gmail       | `gmail.com`, `googlemail.com`          | un mot de passe d'application (validation en deux étapes requise)                            | les deux      |
| Orange      | `orange.fr`, `wanadoo.fr`              | la clé d'accès générée dans l'espace sécurité du compte                                      | les deux      |
| La Poste    | `laposte.net`                          | un mot de passe d'application                                                                | les deux      |
| iCloud Mail | `icloud.com`, `me.com`, `mac.com`      | un mot de passe d'application (double authentification requise)                              | les deux      |
| Fastmail    | `fastmail.com`, `fastmail.fr`          | un mot de passe d'application                                                                | les deux      |
| Infomaniak  | `ik.me`, `etik.com`, `ikmail.com`      | un mot de passe d'appareil, créé dans le Manager (Service Mail, l'adresse, onglet Appareils) | les deux      |
| Proton Mail | `proton.me`, `protonmail.com`, `pm.me` | le mot de passe que Proton Mail Bridge affiche (offre payante de Proton)                     | auto-hébergée |

**Pas encore branchables**, mais déjà au catalogue (l'application les affiche "bientôt") : Free, SFR, Yahoo et AOL, Zoho, OVH, Google Workspace par IMAP et tout autre serveur IMAP, dont le serveur doit être trouvé par autodécouverte, pas encore écrite ; Outlook.com et Microsoft 365, qui passent par l'API de Microsoft (Graph), pas encore branchée.

Le catalogue vit dans [`backend/internal/provider`](backend/internal/provider/catalog.go) (seize entrées, dix-huit routes), et l'écran de connexion affiche ce que le serveur renvoie, sans liste de fournisseurs en dur.

### Gmail par l'API (auto-hébergé)

En auto-hébergé, Gmail et Google Workspace se branchent aussi par l'API Gmail complète, avec **votre propre** projet Google Cloud. Vous en êtes l'unique utilisateur, ce qui vous place dans l'exemption d'usage personnel de Google : ni vérification, ni audit de sécurité, ni plafond.

1. Créez un projet sur [console.cloud.google.com](https://console.cloud.google.com/) et activez l'API Gmail.
2. Configurez l'écran de consentement, puis **cliquez sur Publier l'application**. Sans ce clic vous restez en mode Test, et votre autorisation expire tous les sept jours.
3. Créez un identifiant OAuth de type **Application Web** (pas Desktop), avec `http://localhost:3000/auth/callback` en URI de redirection.
4. Reportez l'identifiant et le secret dans le `.env` :

```env
GMAIL_CLIENT_ID=votre_client_id.apps.googleusercontent.com
GMAIL_CLIENT_SECRET=votre_client_secret
GMAIL_REDIRECT_URL=http://localhost:3000/auth/callback
```

Google affiche un écran d'avertissement à la connexion : c'est normal, vous consentez à une application que vous avez créée vous-même. Sans ces identifiants, une adresse Gmail se branche quand même, par IMAP avec un mot de passe d'application.

### Proton Mail

Proton passe par Bridge, qui n'écoute que sur `127.0.0.1:1143` : le backend doit tourner sur la même machine que Bridge (`make backend` ou `go run`), pas dans Docker. La connexion (STARTTLS) vérifie le certificat avec les autorités de confiance de cette machine, qui doit donc reconnaître celui de Bridge.

## Deux éditions

Le même code tourne de deux façons, et l'édition décide de ce que l'instance peut atteindre.

|                      | Auto-hébergée                                                                         | Service géré                                               |
| -------------------- | ------------------------------------------------------------------------------------- | ---------------------------------------------------------- |
| **Variable**         | `EDITION=self-hosted` (par défaut)                                                    | `EDITION=hosted`                                           |
| **Qui l'exploite**   | Vous                                                                                  | [mailsorter.sohbi.dev](https://mailsorter.sohbi.dev)       |
| **Prix**             | Gratuit, MIT                                                                          | Gratuit jusqu'à 200 analyses IA par mois ; Pro sans limite |
| **Gmail**            | **API complète** avec votre projet Google Cloud, ou IMAP + mot de passe d'application | IMAP + mot de passe d'application                          |
| **Proton**           | Oui, via Bridge                                                                       | Non                                                        |
| **IA**               | Un modèle local, ou votre clé d'API                                                   | Celle de l'instance                                        |
| **Vos identifiants** | Restent chez vous                                                                     | Chez nous, chiffrés                                        |

Dans les deux, chaque compte peut aussi brancher sa propre clé d'IA depuis les Réglages.

**Pourquoi pas l'API Gmail sur le service géré ?** Un client OAuth partagé est plafonné par Google à 100 autorisations pour toute la vie du projet, sans remise à zéro possible. Le catalogue porte cette règle, et un test l'y garde. Le service géré passe donc par IMAP, qui donne accès à presque toute l'application (voir ci-dessous).

## API Gmail ou IMAP

Presque tout fonctionne sur les deux chemins : synchroniser, filtrer (non lus, aujourd'hui, favoris, pièces jointes, volumineux), analyser, ranger un mail, une sélection ou un expéditeur entier, appliquer les propositions de l'IA et son pilote automatique, les règles, le report, le désabonnement, le récap, les pièces jointes, l'annulation, et la protection des expéditeurs.

Ce qui change sur une boîte IMAP :

- **Une étiquette est un dossier.** Classer un mail dans "Factures", à la main, par l'IA, par le pilote automatique ou par une règle, le range dans le dossier "Factures" de la boîte, créé s'il n'existe pas, et il quitte la boîte de réception comme un archivage.
- **Un mail reporté attend dans le dossier "Plus tard"**, créé s'il n'existe pas, et revient seul à l'heure choisie.
- **"Annuler" remet le mail là où Mailsorter l'avait pris**, juste après, après un rangement ou depuis l'historique.
- **Le récap et les mails de désabonnement partent par le serveur d'envoi de la boîte** (SMTP), avec son adresse et son mot de passe d'application.
- **La liste vient d'une copie de la boîte**, mise à jour à chaque synchronisation : un mail arrivé depuis la dernière n'y est pas encore.

Ce qui reste propre à l'API Gmail : les termes de recherche `label:`, `filename:`, `category:`, `has:` autre que `attachment`, `is:` autre que lu, non lu et favori, et `in:` autre que la boîte de réception (ils répondent `501` plutôt que d'être ignorés en silence) ; les compteurs des envoyés, brouillons, spam et corbeille (à zéro sur une boîte IMAP, dont les cartes Total et Spam sont cachées) ; les étiquettes intelligentes, qui n'ont pas d'écran.

<details>
<summary><b>Le détail, sur une boîte IMAP</b></summary>

<br>

**Classer.** Dix nouveaux dossiers au plus à la fois, et jamais un dossier spécial comme la corbeille ou les envoyés. L'IA ne voit pas vos dossiers : le nom qu'elle propose est rapproché ensuite, chez Mailsorter, de vos dossiers existants ("Facture" va dans votre "Factures").

**Les règles.** Une règle qui étiquette range le mail dans le dossier de ce nom, comme une proposition de l'IA. Un mail ne va qu'à un endroit : la corbeille si la règle supprime, sinon le dossier si elle classe, sinon l'archive. Avec l'option "Appliquer à chaque synchronisation", elles ne rangent que les mails qui arrivent après l'activation et après le branchement de la boîte : ni ceux déjà là, ni ceux de la toute première synchronisation, ni un mail remis par "Annuler".

**Le report.** Si un autre logiciel sort le mail de "Plus tard" entre-temps, Mailsorter le laisse où il est.

**Le désabonnement.** Le lien en un clic est appelé par le serveur, jamais vers une adresse privée (le lien vous est alors rendu à ouvrir). Une page de désabonnement s'ouvre dans un nouvel onglet. Une lettre qui ne propose qu'une adresse reçoit le mail de désabonnement depuis votre adresse si cette adresse est chez l'expéditeur lui-même (sinon votre messagerie s'ouvre pour que vous l'envoyiez), avec un texte toujours le même, une seule fois par jour, et l'écran dit à qui il est parti.

**Le récap quotidien** part du serveur d'envoi au catalogue pour votre fournisseur, connecté avec l'adresse et le mot de passe d'application de la boîte, de votre adresse à votre adresse.

**Le lecteur** montre les pièces jointes, les télécharge telles qu'elles ont été envoyées, et dessine à leur place les images que le mail intègre.

**Débrancher la boîte** efface sa copie et les propositions de l'IA en attente, met fin à ses reports (les mails restent dans "Plus tard"), et ses actions de l'historique ne s'annulent plus : une autre boîte branchée ensuite repart de zéro, et une page restée ouverte sur l'ancienne demande d'être rechargée au lieu d'agir. **Changer le mot de passe d'application** garde la même boîte, et tout ce qui en est gardé.

**Une limite ponctuelle de mise à jour.** La version qui rattache chaque donnée à sa boîte a une limite, une seule fois : si le mot de passe d'application avait été changé, ou la même boîte rebranchée, avant cette mise à jour, "Annuler" n'est plus proposé sur les actions plus anciennes. Rien ne bouge par erreur : ces actions deviennent seulement définitives.

</details>

## IA locale

Une boîte mail contient des factures, des relevés bancaires, des échanges privés. Avec un modèle local, l'analyse reste sur votre réseau : aucun extrait ne part chez un fournisseur d'IA, elle ne coûte rien, et elle tourne même si un fournisseur tombe.

### Lancer avec Ollama

1. Installez [Ollama](https://ollama.com) et téléchargez un modèle :

   ```bash
   ollama pull qwen3.5:9b
   ```

2. Faites écouter Ollama au-delà de la boucle locale, sinon le conteneur ne le voit pas : `OLLAMA_HOST=0.0.0.0` dans l'environnement d'Ollama, puis redémarrez-le.

3. Dans le `.env`, nommez le modèle et laissez `MISTRAL_API_KEY` vide (sinon Mistral passe en premier) :

   ```env
   OLLAMA_MODEL=qwen3.5:9b
   ```

4. `make up`, puis vérifiez dans `make logs` que le backend annonce `AI providers initialized: ollama`.

Par défaut, `make up` cherche Ollama sur la machine qui fait tourner Docker (`http://host.docker.internal:11434`, résolu sur Linux aussi). Si le modèle tourne sur un autre ordinateur, celui qui a la carte graphique par exemple :

```env
OLLAMA_BASE_URL=http://192.168.1.50:11434
```

Ollama n'a pas d'authentification : écouter sur `0.0.0.0` l'ouvre à tout votre réseau local. Gardez-le sur un réseau de confiance, ou fermez le port au pare-feu.

### Choisir un modèle

Le modèle reçoit les emails par lots de 8 et répond en JSON : une action, une étiquette, un score de confiance et une raison. Le cache et le pilote automatique passent avant lui : il ne voit que ce qui n'a pas encore été jugé.

| Mémoire de la carte graphique | Point de départ (novembre 2026)                                            | Poids   |
| ----------------------------- | -------------------------------------------------------------------------- | ------- |
| 8 Go                          | Qwen3.5 9B : `qwen3.5:9b`                                                  | 6,6 Go  |
| 16 Go                         | Qwen3.8 27B, quantifié IQ4_XS : `hf.co/unsloth/Qwen3.8-27B-GGUF:UD-IQ4_XS` | 14,4 Go |

Sur 16 Go, prenez bien la quantification IQ4_XS : le `qwen3.8:27b` du catalogue Ollama pèse 18 Go et déborde de la carte, ce qui renvoie une partie du calcul sur le processeur. Les modèles ouverts changent tous les mois, et tout modèle qui répond en JSON convient : ce tableau est un point de départ, pas une liste fermée.

Mailsorter demande au modèle de ne pas réfléchir à voix haute (`think: false`) : un tri n'a besoin que d'une réponse courte. Si le modèle tarde quand même, l'erreur le dit (`ollama timeout`) au lieu de parler de réseau. Plus le modèle est gros, moins il se trompe sur les cas limites, ce qui compte avant de le laisser agir en tâche de fond. Quel que soit le modèle, le pilote automatique n'archive ni ne supprime jamais un expéditeur protégé.

### llama.cpp, LM Studio, vLLM

Tout serveur compatible OpenAI convient. `OPENAI_BASE_URL` est l'adresse complète de la route de chat ; la clé n'est pas lue par un serveur local, mais ne doit pas être vide :

```env
OPENAI_BASE_URL=http://host.docker.internal:1234/v1/chat/completions
OPENAI_API_KEY=local
OPENAI_MODEL=le-nom-du-modele-charge
```

### Plusieurs fournisseurs, et le repli

Chaque fournisseur configuré dans le `.env` entre dans la liste, dans cet ordre : Mistral, OpenAI, Anthropic, Ollama. `AI_FALLBACK_PROVIDER` fait passer celui qu'il nomme juste après Mistral. Sur une erreur transitoire (429, erreur 5xx, délai dépassé, serveur injoignable), le suivant prend le relais ; une erreur définitive (clé refusée, requête invalide) s'arrête là.

Modèles par défaut : `mistral-small-latest` (Mistral), `gpt-6-luna` (OpenAI), `claude-haiku-5-5` (Anthropic). Ollama n'entre dans la liste que si `OLLAMA_MODEL` est renseigné.

Les variables `OLLAMA_*`, `OPENAI_*`, `ANTHROPIC_*` et `AI_FALLBACK_PROVIDER` arrivent au conteneur par `compose.local.yml`, le fichier qu'empile `make up`, ou sont lues directement par `make backend`. Le `docker-compose.yml` du déploiement ne transmet que `MISTRAL_*`.

**Pourquoi dans le `.env` et pas dans les Réglages ?** Les Réglages laissent chaque compte brancher sa propre clé (Mistral, OpenAI, Anthropic, Ollama ou un serveur compatible OpenAI), essayée avant celles de l'instance. Mais une adresse saisie là doit être en `https`, et ni `localhost`, ni un nom en `.local`, ni une adresse IP privée n'y est acceptée. Un modèle sur votre réseau est un choix de l'instance : il se règle dans le `.env`, par celui qui l'installe.

## Sous le capot

Les décisions d'ingénierie qui valent le détour, avec leur point d'entrée dans le code.

- **Le moteur de règles est pur.** [`internal/rules`](backend/internal/rules) ne fait aucune entrée-sortie : des emails et des règles entrent, des décisions sortent. L'aperçu et l'application réelle passent par la même fonction, donc l'aperçu ne peut pas mentir.
- **Aucun gestionnaire ne connaît les libellés de Gmail.** [`internal/mailbox`](backend/internal/mailbox/mailbox.go) tient un vocabulaire d'actions neutre et sa traduction par transport. `INBOX`, `TRASH`, `UNREAD` et `STARRED` apparaissaient 51 fois dans l'arbre ; ils ne vivent plus que là et dans le client Gmail. L'IMAP a sa traduction à côté, en dossiers et en drapeaux.
- **L'édition est une donnée, pas un commentaire.** [`internal/provider`](backend/internal/provider/catalog.go) déclare quelle route existe dans quelle édition, et un test refuse que le catalogue propose un jour l'API Gmail au service géré. C'est le genre de règle qu'on redécouvre sinon au 101e utilisateur.
- **L'IA coûte cher, on l'évite.** Un cache d'analyses indexé sur l'expéditeur et l'objet, **partagé entre tous les utilisateurs** : un email déjà jugé pour quelqu'un d'autre ne repasse pas par le modèle. Le reste part par lots de 8, avec repli email par email si la réponse ne s'aligne pas.
- **Un 429 ne ruine pas un lot.** Les clients Gmail et Mistral réessaient les erreurs transitoires avec un backoff exponentiel et du jitter, en honorant `Retry-After` ; OpenAI et Anthropic avec le même backoff. Les 4xx échouent vite, et le registre passe au fournisseur d'IA suivant.
- **Des sessions sans bibliothèque.** Un jeton HMAC-SHA256 maison, expirant, signé par une clé dérivée du secret maître sous un label distinct de celle du `state` OAuth : l'un ne peut pas être rejoué comme l'autre. Le middleware retire l'en-tête `X-User-Email` envoyé par le client avant de le poser lui-même.
- **Les identifiants ne dorment pas en clair.** Jetons Google, mots de passe des boîtes et clés d'IA personnelles sont chiffrés en AES-256-GCM avant d'atteindre la base. Un jeton illisible devient un 401 qui relance la connexion, jamais un 500.
- **Un seul catalogue de données.** [`internal/account`](backend/internal/account/account.go) déclare une fois les collections d'un utilisateur, et cette liste pilote **à la fois** l'export et la suppression RGPD : impossible d'exporter ce qu'on ne sait pas effacer, ou d'effacer ce qu'on n'a jamais montré.
- **Le récap part de votre compte.** Aucun service d'envoi tiers : par l'API Gmail, ou par le serveur d'envoi de votre boîte IMAP ([`internal/smtpsend`](backend/internal/smtpsend/smtpsend.go) : TLS obligatoire, certificat vérifié).

## Architecture

```mermaid
flowchart LR
  U([Navigateur]) --> F["Frontend<br/>React + Tailwind<br/>nginx"]
  F -->|"/api"| B["Backend<br/>Go, REST"]
  B --> M[("MongoDB")]
  B --> X{{"internal/mailbox<br/>verbes neutres"}}
  X --> G([API Gmail])
  X --> I([IMAP])
  X -.->|a venir| GR([Microsoft Graph])
  B --> AI(["Modèle IA<br/>Ollama en local, ou API"])
  B -.->|tickers| S["Boucles de fond<br/>analyse, synchro, report, récap"]
```

| Brique   | Stack                                                                               | Rôle                                                                |
| -------- | ----------------------------------------------------------------------------------- | ------------------------------------------------------------------- |
| Frontend | React 18, Tailwind, Axios                                                           | Cockpit de tri, design system maison, zéro librairie d'icônes       |
| Backend  | Go 1.26, Gorilla Mux, OAuth2, go-imap                                               | API REST, orchestration IA, accès aux boîtes, boucles de fond       |
| Base     | MongoDB 7                                                                           | Comptes, copie de la boîte, suggestions, règles, journal d'actions  |
| IA       | Ollama ou un serveur compatible OpenAI en local ; Mistral, OpenAI, Anthropic en API | Classification des emails, avec repli automatique de l'un à l'autre |

Le détail : [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md). Toutes les routes et leurs charges utiles : [`docs/API.md`](docs/API.md). L'historique des phases : [`docs/ROADMAP.md`](docs/ROADMAP.md).

## Développement

```bash
make backend                        # le backend seul sur :8080, après avoir chargé .env
make frontend                       # le frontend de développement sur :3000
cd backend && go test -race ./...   # tests unitaires et d'intégration
make scenarios                      # scénarios d'acceptation, contre un MongoDB jetable
```

`make backend` a besoin d'un MongoDB joignable : `make up` en publie un sur `127.0.0.1:27017`.

**Les scénarios d'acceptation** (`backend/internal/api/scenarios_*_test.go`) décrivent chacun en une phrase ce que fait l'application, et le prouvent contre un vrai MongoDB, un faux Gmail et un vrai serveur IMAP en mémoire. Ils portent le tag `acceptance`, que `go test ./...` ne voit pas : `make scenarios` les joue contre un MongoDB jetable (Docker, ou un `mongod` téléchargé) et imprime un rapport en français.

**La CI** (`.github/workflows/ci.yml`) tourne à chaque push sur `main` et sur chaque PR : `gofmt`, `vet`, `build` et `test -race` sur le backend, les scénarios, le build du frontend, et la construction des deux images Docker.

La carte du dépôt, les conventions et les pièges connus : [`CLAUDE.md`](CLAUDE.md).

<details>
<summary><b>L'API en un coup d'oeil</b></summary>

<br>

| Méthode | Endpoint                                         | Description                                                                               |
| ------- | ------------------------------------------------ | ----------------------------------------------------------------------------------------- |
| `POST`  | `/api/auth/register`, `/api/auth/login`          | Création de compte et connexion par adresse et mot de passe                               |
| `GET`   | `/api/providers`                                 | Les fournisseurs joignables par cette édition                                             |
| `POST`  | `/api/mailbox/connect`                           | Branche une boîte par IMAP, après avoir essayé la connexion                               |
| `PUT`   | `/api/mailbox/password`                          | Nouveau mot de passe d'application pour la boîte branchée, essayé avant d'être enregistré |
| `GET`   | `/api/emails`                                    | Liste paginée de la boîte (sans les corps)                                                |
| `GET`   | `/api/emails/{id}`                               | Un message avec son corps décodé et ses pièces jointes                                    |
| `POST`  | `/api/emails/action`                             | Action directe sur un message                                                             |
| `POST`  | `/api/emails/batch-action`, `/batch-undo`        | Une action sur toute une sélection, et sa réversion                                       |
| `POST`  | `/api/emails/snooze`                             | Reporte un email, qui revient tout seul                                                   |
| `POST`  | `/api/ai/analyze`                                | Suggestions de tri (cache, puis lots)                                                     |
| `POST`  | `/api/ai/analyze-async`                          | Job d'analyse non bloquant, avec progression                                              |
| `GET`   | `/api/rules`, `POST` `/api/rules/preview`        | Règles déterministes et leur aperçu                                                       |
| `GET`   | `/api/subscriptions`, `POST` `/api/unsubscribe`  | Newsletters détectées, désabonnement                                                      |
| `GET`   | `/api/activity/log`, `POST` `/api/activity/undo` | Journal des actions et annulation                                                         |
| `GET`   | `/api/account/export`, `DELETE` `/api/account`   | Export et suppression RGPD                                                                |
| `GET`   | `/health`, `/metrics`                            | Ping MongoDB, build, uptime, compteurs                                                    |

Les 80 routes (71 chemins) et leurs charges utiles : [`docs/API.md`](docs/API.md).

</details>

## Licence

MIT. Faites-en ce que vous voulez.
