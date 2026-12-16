import { getLocale } from "../i18n";

const TEXTS = {
  wrong_account: [
    "Cette connexion a été faite avec un autre compte Plex. Envoie le lien à cette personne.",
    "That sign-in was made with another Plex account. Send the link to this person.",
  ],
  login_failed: [
    "La connexion Plex n’a pas fonctionné. Réessaie.",
    "Plex sign-in didn’t work. Try again.",
  ],
  auto: [
    "Ether récupère automatiquement l’accès de cette personne auprès de plex.tv. Rien à saisir.",
    "Ether gets this person’s access from plex.tv automatically. Nothing to enter.",
  ],
  saved: [
    "L’accès de cette personne à ce serveur est enregistré.",
    "This person’s access to this server is saved.",
  ],
  no_share: [
    "plex.tv n’indique aucun partage de ce serveur pour cette personne. Pour importer sa bibliothèque vue ou envoyer vers Plex, elle doit se connecter une fois avec Plex. L’historique de lecture est lu sans cela.",
    "plex.tv lists no share of this server for this person. To import their watched library or send to Plex, they need to sign in with Plex once. Playback history is read without it.",
  ],
  save_first: [
    "Enregistre d’abord cette association, puis utilise « Se connecter avec Plex » ici.",
    "Save this match first, then sign in with Plex here.",
  ],
  send_link: [
    "Envoie ce lien à cette personne. Ether attend sa validation.",
    "Send this link to this person. Ether is waiting for them to approve it.",
  ],
  sign_in: ["Se connecter avec Plex", "Sign in with Plex"],
  cancel: ["Annuler", "Cancel"],
  owner_failed: [
    "La connexion Plex n’a pas fonctionné ou a expiré. Réessaie.",
    "Plex sign-in didn’t work or expired. Try again.",
  ],
  owner_waiting: [
    "Valide la connexion dans la fenêtre Plex. Si elle ne s’est pas ouverte, utilise ce lien :",
    "Approve the sign-in in the Plex window. If it didn’t open, use this link:",
  ],
  open_plex: ["Ouvrir Plex", "Open Plex"],
  pick_server: ["Choisis ton serveur :", "Choose your server:"],
  no_server: [
    "Ce compte Plex ne possède pas ce serveur, ou aucun serveur.",
    "This Plex account doesn’t own this server, or any server.",
  ],
  picked: [
    "Connecté. Vérifie l’adresse, puis enregistre.",
    "Signed in. Check the address, then save.",
  ],
  no_address: [
    "Connecté, mais aucune adresse publiée par Plex ne répond depuis Ether. Saisis l’adresse, puis enregistre.",
    "Signed in, but no address published by Plex answers from Ether. Enter the address, then save.",
  ],
  advanced: ["Options avancées : saisir un jeton", "Advanced: enter a token"],
  address_not_published: [
    "Cette adresse n’est pas une de celles que Plex publie pour ce serveur. Ajoute-la dans Plex (Réglages → Réseau → URL d’accès personnalisées), ou saisis le jeton dans « Options avancées ».",
    "This isn’t one of the addresses Plex publishes for this server. Add it in Plex (Settings → Network → Custom server access URLs), or enter the token under Advanced.",
  ],
  account_token: [
    "L’accès de cette personne au serveur a été refusé. L’envoi et les imports complets sont en pause pour elle.",
    "This person’s access to the server was refused. Sending and full imports are paused for them.",
  ],
  plex_tv: [
    "plex.tv n’a pas répondu. Ether réessaiera.",
    "plex.tv didn’t answer. Ether will try again.",
  ],
  blocked: [
    "Le serveur refuse les connexions depuis l’adresse d’Ether, quel que soit le jeton. Vérifie son pare-feu, son reverse proxy ou CrowdSec, puis choisis « Synchroniser maintenant ».",
    "The server refuses connections from Ether’s address, whatever the token. Check its firewall, reverse proxy or CrowdSec, then choose Sync now.",
  ],
} as const;

export function plexPersonText(key: keyof typeof TEXTS): string {
  return TEXTS[key][getLocale().startsWith("fr") ? 0 : 1];
}

/** Texte Remix d'un code de problème ou d'erreur de la synchro Plex, ou "". */
export function psePlexSyncText(code: string | undefined): string {
  switch (code) {
    case "login_expired":
      return plexPersonText("owner_failed");
    case "needs_token":
    case "no_share":
      return plexPersonText("no_share");
    case "account_token":
    case "plex_tv":
    case "blocked":
    case "address_not_published":
      return plexPersonText(code);
    default:
      return "";
  }
}
