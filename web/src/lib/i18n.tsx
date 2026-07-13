// A tiny, zero-dependency i18n layer. The daemon ships no runtime deps and the
// SPA stays lean, so instead of pulling in i18next we keep flat-ish dictionaries
// and a `t(key, vars)` resolver. Keys are dot-paths ("setup.admin.title"); a
// missing key in a non-English locale falls back to English, then to the key
// itself, so a half-translated locale degrades gracefully rather than blanking.
//
// Coverage today is the first-boot wizard (the screen most people see once, in
// their own language). Other pages can be migrated onto `t()` incrementally —
// the infrastructure is already whole.

import { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";
import type { ReactNode } from "react";

export type Lang = "en" | "fr" | "es" | "de" | "sv";

// The languages offered in the picker, in display order. Labels are shown in
// their own language (Apple-style); no flags.
export const LANGUAGES: { code: Lang; label: string }[] = [
  { code: "en", label: "English" },
  { code: "fr", label: "Français" },
  { code: "es", label: "Español" },
  { code: "de", label: "Deutsch" },
  { code: "sv", label: "Svenska" },
];

// A curated region list. `code` is the ISO-3166 alpha-2 country code, which
// doubles as the Wi-Fi regulatory domain the hotspot broadcasts under.
export const REGIONS: { code: string; name: string }[] = [
  { code: "US", name: "United States" },
  { code: "CA", name: "Canada" },
  { code: "GB", name: "United Kingdom" },
  { code: "IE", name: "Ireland" },
  { code: "FR", name: "France" },
  { code: "DE", name: "Germany" },
  { code: "ES", name: "Spain" },
  { code: "PT", name: "Portugal" },
  { code: "IT", name: "Italy" },
  { code: "NL", name: "Netherlands" },
  { code: "BE", name: "Belgium" },
  { code: "CH", name: "Switzerland" },
  { code: "AT", name: "Austria" },
  { code: "SE", name: "Sweden" },
  { code: "NO", name: "Norway" },
  { code: "DK", name: "Denmark" },
  { code: "FI", name: "Finland" },
  { code: "PL", name: "Poland" },
  { code: "CZ", name: "Czechia" },
  { code: "GR", name: "Greece" },
  { code: "AU", name: "Australia" },
  { code: "NZ", name: "New Zealand" },
  { code: "JP", name: "Japan" },
  { code: "BR", name: "Brazil" },
  { code: "MX", name: "Mexico" },
  { code: "IN", name: "India" },
];

// Each locale is a nested object; `t` walks it by the dot-path. English is the
// source of truth and the fallback for any key another locale hasn't translated.
type Dict = Record<string, unknown>;

const en = {
  wizard: {
    eyebrow: "First-time setup",
    title: "Let's get you online",
    subtitle: "A few quick steps to configure your Portus.",
    back: "Back",
    continue: "Continue",
    finish: "Finish setup",
    done: "Router configured — please sign in.",
    steps: {
      language: "Language",
      admin: "Admin",
      hotspot: "Hotspot",
      internet: "Internet",
      review: "Review",
    },
  },
  language: {
    title: "Language & region",
    hint: "Pick your language and where this router will be used.",
    choose: "Language",
    region: "Region",
    regionHint: "Sets the Wi-Fi channels your hotspot is allowed to use — pick where you are.",
    regionPlaceholder: "Select your country…",
  },
  admin: {
    title: "Create an admin password",
    hint: "You'll use this to sign in and manage the router.",
    note: "This is also your router's system password: it signs you in over SSH and to the operating system, not just this dashboard. Keep it safe.",
    password: "Admin password",
    passwordPlaceholder: "At least 8 characters",
    confirm: "Confirm password",
    confirmPlaceholder: "Repeat it",
    errShort: "Password must be at least 8 characters.",
    errMatch: "Passwords don't match.",
  },
  hotspot: {
    title: "Your Wi-Fi hotspot",
    hint: "The network your devices will connect to.",
    note: "This password is what your phones and laptops type to join the hotspot. It's separate from the admin password.",
    ssid: "Network name (SSID)",
    password: "Wi-Fi password",
    passwordPlaceholder: "At least 8 characters",
    advanced: "Advanced",
    advancedHint: "Detected automatically on first boot — only change these if you know you need to.",
    country: "Country code",
    broadcastOn: "Broadcast on",
    noAp: "no AP",
    errSSID: "Network name is required.",
    errPassword: "Wi-Fi password must be at least 8 characters.",
    errCountry: "Country must be a 2-letter code (e.g. US).",
    errIface: "Pick an interface to broadcast on.",
  },
  internet: {
    title: "How does it reach the internet?",
    hint: "Wired is plug-and-play; Wi-Fi lets the Pi join an existing network.",
    ethernet: "Ethernet",
    ethernetDesc: "Upstream comes from the wired port. Nothing else to configure.",
    wifi: "Wi-Fi",
    wifiDesc: "Join an existing Wi-Fi network as the uplink.",
    ifaceLabel: "Wi-Fi interface",
    ifacePlaceholder: "Select…",
    scanning: "Scanning the airwaves…",
    none: "No networks in range.",
    scanTitle: "Nearby networks",
    scanHint: "Tap a network to join it as your uplink. You can also do this later.",
    connected: "Connected to {ssid}.",
    errIface: "Pick the Wi-Fi interface for internet.",
  },
  review: {
    title: "Review & finish",
    hint: "Confirm the details, then we'll bring everything up.",
    language: "Language",
    region: "Region",
    hotspot: "Hotspot",
    broadcastOn: "Broadcast on",
    country: "Country",
    internet: "Internet",
    viaWifi: "Wi-Fi via {iface}",
    note: "When you finish, the hotspot restarts to apply these settings. If you're connected to it right now, your device will drop for a few seconds and then reconnect on its own — that's expected.",
  },
  join: {
    password: "Password for {ssid}",
    username: "Username",
    connect: "Connect",
    connecting: "Connecting…",
  },
} as const;

const fr: Dict = {
  wizard: {
    eyebrow: "Configuration initiale",
    title: "Mettons-vous en ligne",
    subtitle: "Quelques étapes rapides pour configurer votre Portus.",
    back: "Retour",
    continue: "Continuer",
    finish: "Terminer",
    done: "Routeur configuré — veuillez vous connecter.",
    steps: {
      language: "Langue",
      admin: "Admin",
      hotspot: "Point d'accès",
      internet: "Internet",
      review: "Récapitulatif",
    },
  },
  language: {
    title: "Langue et région",
    hint: "Choisissez votre langue et le lieu d'utilisation du routeur.",
    choose: "Langue",
    region: "Région",
    regionHint: "Détermine les canaux Wi-Fi autorisés pour votre point d'accès — indiquez où vous êtes.",
    regionPlaceholder: "Sélectionnez votre pays…",
  },
  admin: {
    title: "Créer un mot de passe administrateur",
    hint: "Il vous servira à vous connecter et à gérer le routeur.",
    note: "C'est aussi le mot de passe système du routeur : il vous connecte en SSH et au système d'exploitation, pas seulement à ce tableau de bord. Gardez-le en lieu sûr.",
    password: "Mot de passe administrateur",
    passwordPlaceholder: "Au moins 8 caractères",
    confirm: "Confirmer le mot de passe",
    confirmPlaceholder: "Répétez-le",
    errShort: "Le mot de passe doit comporter au moins 8 caractères.",
    errMatch: "Les mots de passe ne correspondent pas.",
  },
  hotspot: {
    title: "Votre point d'accès Wi-Fi",
    hint: "Le réseau auquel vos appareils se connecteront.",
    note: "Ce mot de passe est celui que vos téléphones et ordinateurs saisiront pour rejoindre le point d'accès. Il est distinct du mot de passe administrateur.",
    ssid: "Nom du réseau (SSID)",
    password: "Mot de passe Wi-Fi",
    passwordPlaceholder: "Au moins 8 caractères",
    advanced: "Avancé",
    advancedHint: "Détecté automatiquement au premier démarrage — ne le changez que si nécessaire.",
    country: "Code pays",
    broadcastOn: "Diffuser sur",
    noAp: "pas d'AP",
    errSSID: "Le nom du réseau est requis.",
    errPassword: "Le mot de passe Wi-Fi doit comporter au moins 8 caractères.",
    errCountry: "Le pays doit être un code à 2 lettres (ex. US).",
    errIface: "Choisissez une interface pour diffuser.",
  },
  internet: {
    title: "Comment accède-t-il à Internet ?",
    hint: "Le filaire est prêt à l'emploi ; le Wi-Fi permet au Pi de rejoindre un réseau existant.",
    ethernet: "Ethernet",
    ethernetDesc: "La liaison vient du port filaire. Rien d'autre à configurer.",
    wifi: "Wi-Fi",
    wifiDesc: "Rejoindre un réseau Wi-Fi existant comme liaison montante.",
    ifaceLabel: "Interface Wi-Fi",
    ifacePlaceholder: "Sélectionner…",
    scanning: "Analyse des ondes…",
    none: "Aucun réseau à portée.",
    scanTitle: "Réseaux à proximité",
    scanHint: "Touchez un réseau pour le rejoindre comme liaison. Vous pourrez aussi le faire plus tard.",
    connected: "Connecté à {ssid}.",
    errIface: "Choisissez l'interface Wi-Fi pour Internet.",
  },
  review: {
    title: "Vérifier et terminer",
    hint: "Confirmez les détails, puis nous activerons tout.",
    language: "Langue",
    region: "Région",
    hotspot: "Point d'accès",
    broadcastOn: "Diffuser sur",
    country: "Pays",
    internet: "Internet",
    viaWifi: "Wi-Fi via {iface}",
    note: "À la fin, le point d'accès redémarre pour appliquer ces réglages. Si vous y êtes connecté, votre appareil se déconnectera quelques secondes puis se reconnectera tout seul — c'est normal.",
  },
  join: {
    password: "Mot de passe pour {ssid}",
    username: "Nom d'utilisateur",
    connect: "Se connecter",
    connecting: "Connexion…",
  },
};

const es: Dict = {
  wizard: {
    eyebrow: "Configuración inicial",
    title: "Vamos a conectarte",
    subtitle: "Unos pasos rápidos para configurar tu Portus.",
    back: "Atrás",
    continue: "Continuar",
    finish: "Finalizar",
    done: "Router configurado — inicia sesión, por favor.",
    steps: {
      language: "Idioma",
      admin: "Admin",
      hotspot: "Punto de acceso",
      internet: "Internet",
      review: "Resumen",
    },
  },
  language: {
    title: "Idioma y región",
    hint: "Elige tu idioma y dónde se usará este router.",
    choose: "Idioma",
    region: "Región",
    regionHint: "Define los canales Wi-Fi permitidos para tu punto de acceso — indica dónde estás.",
    regionPlaceholder: "Selecciona tu país…",
  },
  admin: {
    title: "Crea una contraseña de administrador",
    hint: "La usarás para iniciar sesión y gestionar el router.",
    note: "Esta también es la contraseña del sistema del router: te da acceso por SSH y al sistema operativo, no solo a este panel. Guárdala bien.",
    password: "Contraseña de administrador",
    passwordPlaceholder: "Al menos 8 caracteres",
    confirm: "Confirmar contraseña",
    confirmPlaceholder: "Repítela",
    errShort: "La contraseña debe tener al menos 8 caracteres.",
    errMatch: "Las contraseñas no coinciden.",
  },
  hotspot: {
    title: "Tu punto de acceso Wi-Fi",
    hint: "La red a la que se conectarán tus dispositivos.",
    note: "Esta contraseña es la que escribirán tus teléfonos y portátiles para unirse al punto de acceso. Es distinta de la de administrador.",
    ssid: "Nombre de red (SSID)",
    password: "Contraseña Wi-Fi",
    passwordPlaceholder: "Al menos 8 caracteres",
    advanced: "Avanzado",
    advancedHint: "Detectado automáticamente en el primer arranque — cámbialo solo si lo necesitas.",
    country: "Código de país",
    broadcastOn: "Emitir en",
    noAp: "sin AP",
    errSSID: "El nombre de red es obligatorio.",
    errPassword: "La contraseña Wi-Fi debe tener al menos 8 caracteres.",
    errCountry: "El país debe ser un código de 2 letras (p. ej. US).",
    errIface: "Elige una interfaz para emitir.",
  },
  internet: {
    title: "¿Cómo llega a internet?",
    hint: "El cable es enchufar y listo; el Wi-Fi permite al Pi unirse a una red existente.",
    ethernet: "Ethernet",
    ethernetDesc: "El enlace viene del puerto de cable. Nada más que configurar.",
    wifi: "Wi-Fi",
    wifiDesc: "Unirse a una red Wi-Fi existente como enlace.",
    ifaceLabel: "Interfaz Wi-Fi",
    ifacePlaceholder: "Seleccionar…",
    scanning: "Explorando las ondas…",
    none: "No hay redes al alcance.",
    scanTitle: "Redes cercanas",
    scanHint: "Toca una red para unirte como enlace. También puedes hacerlo más tarde.",
    connected: "Conectado a {ssid}.",
    errIface: "Elige la interfaz Wi-Fi para internet.",
  },
  review: {
    title: "Revisar y finalizar",
    hint: "Confirma los detalles y lo activaremos todo.",
    language: "Idioma",
    region: "Región",
    hotspot: "Punto de acceso",
    broadcastOn: "Emitir en",
    country: "País",
    internet: "Internet",
    viaWifi: "Wi-Fi vía {iface}",
    note: "Al finalizar, el punto de acceso se reinicia para aplicar estos ajustes. Si estás conectado a él, tu dispositivo se desconectará unos segundos y volverá a conectarse solo — es lo normal.",
  },
  join: {
    password: "Contraseña de {ssid}",
    username: "Usuario",
    connect: "Conectar",
    connecting: "Conectando…",
  },
};

const de: Dict = {
  wizard: {
    eyebrow: "Ersteinrichtung",
    title: "Bringen wir Sie online",
    subtitle: "Ein paar schnelle Schritte zur Einrichtung Ihres Portus.",
    back: "Zurück",
    continue: "Weiter",
    finish: "Fertigstellen",
    done: "Router eingerichtet — bitte anmelden.",
    steps: {
      language: "Sprache",
      admin: "Admin",
      hotspot: "Hotspot",
      internet: "Internet",
      review: "Überblick",
    },
  },
  language: {
    title: "Sprache & Region",
    hint: "Wählen Sie Ihre Sprache und wo dieser Router genutzt wird.",
    choose: "Sprache",
    region: "Region",
    regionHint: "Legt die erlaubten WLAN-Kanäle Ihres Hotspots fest — wählen Sie Ihren Standort.",
    regionPlaceholder: "Land auswählen…",
  },
  admin: {
    title: "Admin-Passwort erstellen",
    hint: "Damit melden Sie sich an und verwalten den Router.",
    note: "Dies ist zugleich das Systempasswort des Routers: Es meldet Sie per SSH und am Betriebssystem an, nicht nur an diesem Dashboard. Gut aufbewahren.",
    password: "Admin-Passwort",
    passwordPlaceholder: "Mindestens 8 Zeichen",
    confirm: "Passwort bestätigen",
    confirmPlaceholder: "Wiederholen",
    errShort: "Das Passwort muss mindestens 8 Zeichen haben.",
    errMatch: "Die Passwörter stimmen nicht überein.",
  },
  hotspot: {
    title: "Ihr WLAN-Hotspot",
    hint: "Das Netzwerk, mit dem sich Ihre Geräte verbinden.",
    note: "Dieses Passwort geben Ihre Handys und Laptops ein, um dem Hotspot beizutreten. Es ist vom Admin-Passwort getrennt.",
    ssid: "Netzwerkname (SSID)",
    password: "WLAN-Passwort",
    passwordPlaceholder: "Mindestens 8 Zeichen",
    advanced: "Erweitert",
    advancedHint: "Beim ersten Start automatisch erkannt — nur bei Bedarf ändern.",
    country: "Ländercode",
    broadcastOn: "Senden über",
    noAp: "kein AP",
    errSSID: "Netzwerkname ist erforderlich.",
    errPassword: "Das WLAN-Passwort muss mindestens 8 Zeichen haben.",
    errCountry: "Das Land muss ein 2-Buchstaben-Code sein (z. B. US).",
    errIface: "Wählen Sie eine Schnittstelle zum Senden.",
  },
  internet: {
    title: "Wie erreicht er das Internet?",
    hint: "Kabel ist Plug-and-Play; WLAN lässt den Pi einem bestehenden Netz beitreten.",
    ethernet: "Ethernet",
    ethernetDesc: "Die Verbindung kommt vom Kabelanschluss. Nichts weiter einzurichten.",
    wifi: "WLAN",
    wifiDesc: "Einem bestehenden WLAN als Uplink beitreten.",
    ifaceLabel: "WLAN-Schnittstelle",
    ifacePlaceholder: "Auswählen…",
    scanning: "Suche nach Netzwerken…",
    none: "Keine Netzwerke in Reichweite.",
    scanTitle: "Netzwerke in der Nähe",
    scanHint: "Tippen Sie ein Netzwerk an, um es als Uplink zu nutzen. Geht auch später.",
    connected: "Mit {ssid} verbunden.",
    errIface: "Wählen Sie die WLAN-Schnittstelle fürs Internet.",
  },
  review: {
    title: "Prüfen & fertigstellen",
    hint: "Bestätigen Sie die Angaben, dann fahren wir alles hoch.",
    language: "Sprache",
    region: "Region",
    hotspot: "Hotspot",
    broadcastOn: "Senden über",
    country: "Land",
    internet: "Internet",
    viaWifi: "WLAN über {iface}",
    note: "Nach dem Abschluss startet der Hotspot neu, um diese Einstellungen zu übernehmen. Wenn Sie gerade damit verbunden sind, bricht Ihr Gerät kurz ab und verbindet sich von selbst wieder — das ist normal.",
  },
  join: {
    password: "Passwort für {ssid}",
    username: "Benutzername",
    connect: "Verbinden",
    connecting: "Verbinden…",
  },
};

const sv: Dict = {
  wizard: {
    eyebrow: "Förstagångskonfiguration",
    title: "Nu kopplar vi upp dig",
    subtitle: "Några snabba steg för att konfigurera din Portus.",
    back: "Tillbaka",
    continue: "Fortsätt",
    finish: "Slutför",
    done: "Routern är konfigurerad — logga in.",
    steps: {
      language: "Språk",
      admin: "Admin",
      hotspot: "Surfzon",
      internet: "Internet",
      review: "Översikt",
    },
  },
  language: {
    title: "Språk och region",
    hint: "Välj ditt språk och var routern ska användas.",
    choose: "Språk",
    region: "Region",
    regionHint: "Bestämmer vilka Wi-Fi-kanaler din surfzon får använda — välj var du är.",
    regionPlaceholder: "Välj ditt land…",
  },
  admin: {
    title: "Skapa ett administratörslösenord",
    hint: "Det använder du för att logga in och hantera routern.",
    note: "Detta är även routerns systemlösenord: det loggar in dig via SSH och till operativsystemet, inte bara till den här panelen. Förvara det säkert.",
    password: "Administratörslösenord",
    passwordPlaceholder: "Minst 8 tecken",
    confirm: "Bekräfta lösenord",
    confirmPlaceholder: "Upprepa det",
    errShort: "Lösenordet måste vara minst 8 tecken.",
    errMatch: "Lösenorden matchar inte.",
  },
  hotspot: {
    title: "Din Wi-Fi-surfzon",
    hint: "Nätverket som dina enheter ansluter till.",
    note: "Det här lösenordet skriver dina telefoner och datorer in för att ansluta till surfzonen. Det är skilt från administratörslösenordet.",
    ssid: "Nätverksnamn (SSID)",
    password: "Wi-Fi-lösenord",
    passwordPlaceholder: "Minst 8 tecken",
    advanced: "Avancerat",
    advancedHint: "Identifieras automatiskt vid första start — ändra bara om du behöver.",
    country: "Landskod",
    broadcastOn: "Sänd på",
    noAp: "ingen AP",
    errSSID: "Nätverksnamn krävs.",
    errPassword: "Wi-Fi-lösenordet måste vara minst 8 tecken.",
    errCountry: "Landet måste vara en kod med 2 bokstäver (t.ex. US).",
    errIface: "Välj ett gränssnitt att sända på.",
  },
  internet: {
    title: "Hur når den internet?",
    hint: "Kabel är plug-and-play; Wi-Fi låter Pi:n ansluta till ett befintligt nätverk.",
    ethernet: "Ethernet",
    ethernetDesc: "Uppkopplingen kommer från kabelporten. Inget mer att ställa in.",
    wifi: "Wi-Fi",
    wifiDesc: "Anslut till ett befintligt Wi-Fi-nätverk som upplänk.",
    ifaceLabel: "Wi-Fi-gränssnitt",
    ifacePlaceholder: "Välj…",
    scanning: "Söker i etern…",
    none: "Inga nätverk inom räckhåll.",
    scanTitle: "Nätverk i närheten",
    scanHint: "Tryck på ett nätverk för att använda det som upplänk. Du kan även göra detta senare.",
    connected: "Ansluten till {ssid}.",
    errIface: "Välj Wi-Fi-gränssnittet för internet.",
  },
  review: {
    title: "Granska och slutför",
    hint: "Bekräfta uppgifterna, så startar vi allt.",
    language: "Språk",
    region: "Region",
    hotspot: "Surfzon",
    broadcastOn: "Sänd på",
    country: "Land",
    internet: "Internet",
    viaWifi: "Wi-Fi via {iface}",
    note: "När du slutför startar surfzonen om för att tillämpa inställningarna. Om du är ansluten till den nu tappar din enhet kontakten några sekunder och återansluter sedan av sig själv — det är förväntat.",
  },
  join: {
    password: "Lösenord för {ssid}",
    username: "Användarnamn",
    connect: "Anslut",
    connecting: "Ansluter…",
  },
};

const DICTS: Record<Lang, Dict> = { en: en as unknown as Dict, fr, es, de, sv };

// resolve walks a dot-path through a dictionary; returns undefined if any
// segment is missing so the caller can fall back.
function resolve(dict: Dict, path: string): string | undefined {
  let cur: unknown = dict;
  for (const seg of path.split(".")) {
    if (cur && typeof cur === "object" && seg in (cur as Dict)) {
      cur = (cur as Dict)[seg];
    } else {
      return undefined;
    }
  }
  return typeof cur === "string" ? cur : undefined;
}

// Interpolate {name} placeholders from vars.
function fill(str: string, vars?: Record<string, string | number>): string {
  if (!vars) return str;
  return str.replace(/\{(\w+)\}/g, (m, k) => (k in vars ? String(vars[k]) : m));
}

export type TFunc = (key: string, vars?: Record<string, string | number>) => string;

interface LocaleValue {
  lang: Lang;
  setLang: (l: Lang) => void;
  t: TFunc;
}

const LocaleContext = createContext<LocaleValue | null>(null);
const STORAGE_KEY = "portus:lang";

function initialLang(): Lang {
  const saved = typeof localStorage !== "undefined" ? localStorage.getItem(STORAGE_KEY) : null;
  if (saved && saved in DICTS) return saved as Lang;
  const nav = typeof navigator !== "undefined" ? navigator.language.slice(0, 2) : "en";
  return (nav in DICTS ? nav : "en") as Lang;
}

export function LocaleProvider({ children }: { children: ReactNode }) {
  const [lang, setLangState] = useState<Lang>(initialLang);

  const setLang = useCallback((l: Lang) => {
    setLangState(l);
    try {
      localStorage.setItem(STORAGE_KEY, l);
    } catch {
      // Private mode / storage disabled — the choice just won't persist.
    }
  }, []);

  useEffect(() => {
    document.documentElement.lang = lang;
  }, [lang]);

  const t = useCallback<TFunc>(
    (key, vars) => {
      const hit = resolve(DICTS[lang], key) ?? resolve(DICTS.en, key) ?? key;
      return fill(hit, vars);
    },
    [lang],
  );

  const value = useMemo<LocaleValue>(() => ({ lang, setLang, t }), [lang, setLang, t]);
  return <LocaleContext.Provider value={value}>{children}</LocaleContext.Provider>;
}

export function useLocale(): LocaleValue {
  const ctx = useContext(LocaleContext);
  if (!ctx) throw new Error("useLocale must be used inside <LocaleProvider>");
  return ctx;
}
