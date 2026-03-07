# OpenCloud Intranet Portal — Anforderungen & Architektur

**Version:** 1.0  
**Status:** Entwurf  
**Projekt:** Intranet-Portallösung auf Basis OpenCloud (oCIS)

---

## 1. Zielbeschreibung

Das Intranet Portal ist ein eigenständiger, read-only Webdienst, der einen konfigurierten OpenCloud-Space als intranetweites Wiki darstellt. Der Dienst agiert als reine **Präsentationsschicht** — sämtliche Datenhaltung, Rechteverwaltung, Versionierung und das Authoring verbleiben vollständig in OpenCloud.

Mitarbeitende bearbeiten Inhalte direkt im integrierten Markdown-Editor von OpenCloud. Der Portal-Dienst liest diese Inhalte und rendert sie als navigierbare Webseiten.

---

## 2. Abgrenzung der Verantwortlichkeiten

| Verantwortung | OpenCloud | Portal-Dienst |
|---|---|---|
| Markdown erstellen & bearbeiten | ✓ | — |
| Rechteverwaltung (Lesen/Schreiben) | ✓ | — |
| Versionierung / History | ✓ | — |
| Dateiablage (Bilder, Medien) | ✓ | — |
| Kollaboration / Kommentare | ✓ | — |
| HTML-Rendering | — | ✓ |
| Navigation & Sitemap | — | ✓ |
| Bild-Proxy & Transformation | — | ✓ |
| Branding / Layout | — | ✓ |
| Caching | — | ✓ |

Der Portal-Dienst besitzt **keinen eigenen Datenspeicher** und schreibt niemals in den OpenCloud-Space.

---

## 3. Systemarchitektur

```
┌─────────────────────────────────────────────────────────┐
│                     OpenCloud (oCIS)                     │
│                                                          │
│  Intranet-Space                                          │
│  ├── index.md                                            │
│  ├── it/                                                 │
│  │   ├── index.md                                        │
│  │   ├── vpn.md                                          │
│  │   └── hardware.md                                     │
│  ├── hr/                                                 │
│  │   └── onboarding.md                                   │
│  └── media/                                              │
│      └── organigramm.png                                 │
│                                                          │
│  Zugriff: WebDAV (read-only, Service-Account)            │
└────────────────────┬────────────────────────────────────┘
                     │ PROPFIND / GET
                     │ ETag / If-Modified-Since
                     ▼
┌────────────────────────────────────────────────────────┐
│              Portal-Dienst (Go, single binary)          │
│                                                         │
│  ┌─────────────┐  ┌──────────────┐  ┌───────────────┐  │
│  │ WebDAV-     │  │  Markdown-   │  │  Bild-Proxy   │  │
│  │ Client      │  │  Renderer    │  │  + Resize     │  │
│  │ + ETag-     │  │  (goldmark)  │  │  (stdlib)     │  │
│  │ Cache       │  │  + Tags      │  │               │  │
│  └─────────────┘  └──────────────┘  └───────────────┘  │
│  ┌─────────────┐  ┌──────────────┐                      │
│  │ Sitemap /   │  │  Tree-Cache  │                      │
│  │ Navigation  │  │  (TTL +      │                      │
│  │             │  │  Refresh)    │                      │
│  └─────────────┘  └──────────────┘                      │
│                                                         │
│  Konfiguration: Umgebungsvariablen / .env               │
└────────────────────┬───────────────────────────────────┘
                     │ HTTP (Intranet)
                     ▼
              Browser (Mitarbeitende)
              server-side HTML, minimales JS
              KaTeX (CDN) für Mathe
```

---

## 4. Technische Entscheidungen

### 4.1 Implementierungssprache: Go

- Einzelnes statisches Binary (~12 MB), keine Runtime-Abhängigkeit
- `net/http` Stdlib reicht für den gesamten HTTP-Layer
- `html/template` für server-side Rendering — kein Frontend-Framework
- `image/*` Stdlib für Bildtransformationen — keine externe C-Bibliothek
- Triviales Deployment: Binary + `.env` + `static/`
- Container-Image auf `scratch`-Basis: ca. 15 MB total

### 4.2 Markdown-Parser: goldmark

- Gleiche Library wie Hugo, erprobt und stabil
- Erweiterbar über Parser- und Renderer-Extensions
- Unterstützt GFM (GitHub Flavored Markdown): Tabellen, Strikethrough, Task Lists
- Verarbeitung mit `WithUnsafe()` erlaubt eingebettetes HTML aus den Custom Tags

### 4.3 Mathe: KaTeX (CDN)

- Ein `<script>`-Tag, kein Build-Step, kein npm
- Syntax `$inline$` und `$$block$$` identisch mit DokuWiki MathJax-Plugin
- Kein Migrationsaufwand bei Übernahme von DokuWiki-Inhalten

### 4.4 JavaScript-Anteil im Frontend

Minimiert auf das physisch Notwendige:
- KaTeX auto-render (CDN, deferred)
- TOC-Generierung aus H2/H3 (ca. 20 Zeilen)
- Sidebar-Toggle auf Mobile
- Anchor-Links bei Headings

Kein Framework, kein Build-Step, kein `node_modules`.

---

## 5. Verzeichnisstruktur & Navigationslogik

Die Navigation wird **vollautomatisch** aus der Verzeichnisstruktur des OpenCloud-Space abgeleitet.

**Regeln:**

- Ein Verzeichnis erscheint im Menü, wenn es mindestens eine `.md`-Datei enthält (direkt oder in Unterverzeichnissen)
- Verzeichnisse ohne Markdown-Inhalt werden vollständig ausgeblendet
- `index.md` in einem Verzeichnis ist dessen Übersichtsseite — analog zu `index.html` bei Webservern
- URL-Pfade entsprechen der Verzeichnisstruktur ohne Dateiendung

**Beispiel:**

```
Space/it/vpn.md   →   https://intranet.example.com/it/vpn
Space/it/index.md →   https://intranet.example.com/it
Space/index.md    →   https://intranet.example.com/
```

**Menü-Erzeugung:** erfolgt beim Start und bei Cache-Refresh — kein Rebuild bei jedem Request.

---

## 6. Caching-Strategie

### 6.1 Verzeichnisbaum (Tree-Cache)

- Vollständiger Baum wird im Speicher gehalten
- TTL-basierte Invalidierung (konfigurierbar, Standard: 60 Sekunden)
- Expliziter Refresh via `POST /_refresh` (z.B. per Webhook nach Speichern in OpenCloud)

### 6.2 Dateiinhalte (ETag-Cache)

Der Portal-Dienst verwendet **konditionelle WebDAV-Requests**:

```
Erster Request:
  GET /remote.php/dav/spaces/<id>/wiki/seite.md
  → 200 OK + Body + ETag: "abc123"
  → Inhalt wird mit ETag im Speicher gehalten

Folgende Requests (Inhalt unverändert):
  GET /remote.php/dav/spaces/<id>/wiki/seite.md
  If-None-Match: "abc123"
  → 304 Not Modified (kein Body-Transfer)
  → Gecachter Inhalt wird verwendet

Nach Änderung in OpenCloud:
  → 200 OK + neuer Body + neuer ETag
  → Cache wird aktualisiert
```

Bei unverändertem Wiki-Inhalt werden Markdown-Dateien **nicht erneut übertragen** — nur die Metadaten-Anfrage (PROPFIND, wenige Bytes) wird periodisch gestellt.

### 6.3 Bild-Cache

Transformierte Bilder werden mit einem Cache-Key aus `(davPath + Transformationsparameter + ETag)` gehalten. Lädt ein Autor ein neues Bild hoch (anderer ETag), wird der Cache-Key automatisch ungültig.

---

## 7. Bild-Proxy & Transformation

### 7.1 Motivation

Bilder im OpenCloud-Space sind nur für authentifizierte Nutzer zugänglich. Der Portal-Dienst fungiert als Proxy — der Browser erhält eine gewöhnliche `/  _media/`-URL, Credentials werden ausschließlich server-seitig verwendet.

### 7.2 Transformationsparameter

```
GET /_media/<pfad>?w=400             Breite auf 400px (aspect-ratio-erhaltend)
GET /_media/<pfad>?w=800&h=300       Exakte Breite und Höhe
GET /_media/<pfad>?w=800&h=300&fit=cover    Crop auf Zielformat (zentriert)
GET /_media/<pfad>?h=64&fit=inside   Max. 64px hoch, niemals vergrößern
```

**fit-Optionen:**

| Wert | Verhalten |
|------|-----------|
| `cover` | Skalieren bis beide Kanten bedeckt, dann mittig croppen |
| `contain` | Skalieren bis beide Kanten passen, kein Crop |
| `inside` | Wie contain, aber niemals vergrößern |

### 7.3 Implementierung

Reine Go-Stdlib (`image/jpeg`, `image/png`, `image/gif`) — keine externe Bildverarbeitungsbibliothek, keine CGO-Abhängigkeit. Ausreichend für Intranet-Last; bei Bedarf austauschbar gegen `libvips`-basierte Lösung ohne API-Änderung.

---

## 8. Markdown-Erweiterungen (Custom Tags)

Tags werden in `[[doppelten eckigen Klammern]]` geschrieben und **server-seitig** vor dem Markdown-Parsing aufgelöst. Der Browser empfängt fertiges HTML.

### 8.1 Verzeichnis-Listing

```markdown
[[directory:/it/anleitungen]]
[[directory:/it/anleitungen label="IT-Anleitungen" style="cards"]]
[[directory:/it/anleitungen filter="tag:vpn"]]
```

Rendert eine verlinkte Liste oder Kachel-Ansicht aller Seiten in dem Verzeichnis. Mit `filter="tag:xyz"` werden nur Seiten mit dem entsprechenden Frontmatter-Tag angezeigt.

### 8.2 Unterseiten

```markdown
[[children]]
[[children:/projekte style="cards"]]
```

Listet alle direkten Kind-Seiten des aktuellen oder angegebenen Verzeichnisses.

### 8.3 Tag-übergreifende Suche

```markdown
[[tagged:netzwerk]]
[[tagged:anleitung]]
```

Listet alle Seiten im gesamten Space, die in ihrem Frontmatter den angegebenen Tag tragen — unabhängig vom Verzeichnispfad.

### 8.4 Bilder

```markdown
[[img:/media/organigramm.png w=600 fit=inside caption="Stand 2025"]]
[[img:/media/team.jpg w=1200 h=300 fit=cover align=right]]
```

Verknüpft den Bild-Proxy-Endpoint mit optionalen Transformationsparametern.

### 8.5 Inhaltsverzeichnis

```markdown
[[toc]]
```

Generiert automatisch ein TOC aus allen H2- und H3-Überschriften der Seite. Wird client-seitig aus dem bereits gerenderten DOM erzeugt.

### 8.6 Callout-Boxen

```markdown
[[info title="Hinweis" Dieses Feature ist seit Version 2.0 verfügbar.]]
[[warning Bitte vor dem Update ein Backup erstellen.]]
[[tip Mit Strg+K öffnet sich die Schnellsuche.]]
[[danger title="Kritisch" Dieser Vorgang kann nicht rückgängig gemacht werden.]]
```

### 8.7 Badges & Links

```markdown
Status: [[badge text="Aktiv" color="green"]]
Mehr: [[link:/it/vpn label="VPN-Anleitung"]]
```

### 8.8 Transklusion (geplant)

```markdown
[[include:/vorlagen/sicherheitshinweis.md]]
```

Bindet den Inhalt einer anderen Seite vollständig ein. Noch nicht implementiert.

---

## 9. Frontmatter

Jede Markdown-Datei kann einen optionalen YAML-Frontmatter-Block enthalten:

```markdown
---
title: VPN Einrichtung
description: Schritt-für-Schritt-Anleitung für Windows und macOS
tags: [it, netzwerk, anleitung]
author: Max Mustermann
date: 2025-01-15
---

# VPN Einrichtung
...
```

Die Felder werden verwendet für:

- `title` → Seitentitel in `<title>`, Navigation und Breadcrumbs
- `description` → Kachel-Beschreibung bei `style="cards"`
- `tags` → Kachel-Labels + Grundlage für `[[tagged:xyz]]`
- `author` → Kachel-Metazeile
- `date` → Kachel-Metazeile, spätere Sortierung

Der Frontmatter-Block wird **nicht im Browser gerendert**.

---

## 10. DokuWiki-Kompatibilität & Migration

Das Portal ist kein DokuWiki-Klon, übernimmt aber gezielt bewährte Konzepte.

### 10.1 Syntaxvergleich

| Feature | DokuWiki | Portal (GFM) | Kompatibilität |
|---|---|---|---|
| Fett, Kursiv | `**` / `//` | `**` / `*` | Fett identisch, Kursiv manuell anpassen |
| Überschriften | `====== H1 ======` | `# H1` | Migration nötig |
| Interne Links | `[[seite\|Label]]` | `[Label](pfad)` | Migration nötig |
| Bilder | `{{bild.png?200x50}}` | `[[img:]]`-Tag | Automatisch konvertierbar |
| Tabellen | `^\|`-Syntax + colspan | GFM `\|`-Syntax | Colspan entfällt |
| Mathe | `$$...$$` (MathJax-Plugin) | `$$...$$` (KaTeX) | **Identisch, kein Aufwand** |
| Fußnoten | `((Text))` | `[^1]` | Migration nötig |
| Unterstrichen | `__Text__` | `<u>Text</u>` | Über Raw-HTML möglich |
| Code-Blöcke | `` <code lang> `` | Backtick-Fences | Migration nötig |
| Include | `{{page>seite}}` | `[[include:]]` (geplant) | Konzept übernommen |
| Namespace-Hierarchie | `:it:netzwerk:vpn` | Ordnerstruktur | Konzept identisch |

### 10.2 Migrationsstrategie

Eine vollständige DokuWiki-Migration ist mit `pandoc` oder einem einfachen Konvertierungsskript möglich. Priorität bei der Konvertierung:

1. Überschriften (`======` → `#`)
2. Kursiv (`//` → `*`)
3. Links (`[[seite|Label]]` → `[Label](/seite)`)
4. Code-Blöcke (`<code>` → Backtick-Fence)
5. Bilder (`{{bild.png?200x50}}` → `[[img:/media/bild.png w=200 h=50]]`)

Mathe-Formeln (`$$...$$`) können unverändert übernommen werden.

---

## 11. Konfiguration

Alle Parameter werden über Umgebungsvariablen oder eine `.env`-Datei gesetzt.

| Variable | Beschreibung | Standard |
|---|---|---|
| `PORT` | HTTP-Port | `3000` |
| `BASE_URL` | Öffentliche URL (für Sitemap) | `http://localhost:3000` |
| `CACHE_TTL_SEC` | Tree-Cache-Lebensdauer in Sekunden | `60` |
| `REFRESH_TOKEN` | Token für `POST /_refresh` | — |
| `SITE_NAME` | Titel in Header und `<title>` | `Intranet Portal` |
| `SITE_SUBTITLE` | Untertitel im Header | — |
| `LOGO_URL` | URL zum Logo | — |
| `FOOTER_HTML` | HTML-Inhalt des Footers | — |
| `CUSTOM_CSS` | CSS-Snippet (überschreibt Variablen) | — |
| `OC_BASE_URL` | HTTPS-URL der OpenCloud-Instanz | **Pflicht** |
| `OC_USERNAME` | Service-Account Benutzername | **Pflicht** |
| `OC_PASSWORD` | Service-Account Passwort | **Pflicht** |
| `OC_SPACE_ID` | Space-ID aus den Space-Einstellungen | **Pflicht** |
| `OC_SPACE_PATH` | Unterordner im Space als Wiki-Root | — |

### Service-Account einrichten (OpenCloud)

1. Admin-Konsole → Benutzer → `portal-reader` anlegen
2. Intranet-Space → Mitglieder → `portal-reader` mit Rolle **Betrachter** hinzufügen
3. Space-ID aus der URL oder den Space-Einstellungen kopieren
4. `OC_PASSWORD` **niemals** in Git — ausschließlich über Secrets/Vault setzen

---

## 12. HTTP-Endpunkte

| Methode | Pfad | Beschreibung |
|---|---|---|
| `GET` | `/` | Startseite (`index.md`) |
| `GET` | `/<pfad>` | Wiki-Seite (`<pfad>.md`) |
| `GET` | `/_media/<pfad>` | Medien-Proxy mit optionalen Transform-Parametern |
| `GET` | `/_sitemap.xml` | XML-Sitemap (automatisch aus Verzeichnisstruktur) |
| `GET` | `/_health` | Health-Check (`{"status":"ok"}`) |
| `POST` | `/_refresh` | Cache invalidieren (Header: `X-Refresh-Token`) |
| `GET` | `/static/*` | Statische Assets (CSS, JS, Logos) |

---

## 13. Deployment

### Binary

```bash
go build -o portal ./cmd/portal
OC_BASE_URL=https://cloud.example.com \
OC_USERNAME=portal-reader \
OC_PASSWORD=... \
OC_SPACE_ID=... \
./portal
```

### Docker

```bash
docker compose up -d
```

Container-Image: `scratch`-Basis, ca. 15 MB. Keine Runtime außer dem Binary selbst.

### Reverse Proxy (Traefik / nginx)

Der Dienst lauscht auf HTTP. TLS-Terminierung erfolgt im vorgelagerten Reverse Proxy. Kein eigenes TLS nötig.

---

## 14. Roadmap

| Priorität | Feature | Beschreibung |
|---|---|---|
| Hoch | `[[include:]]` | Transklusion: Seite in Seite einbetten |
| Hoch | OpenCloud Webhook | Sofortige Cache-Invalidierung nach Speichern |
| Mittel | Volltext-Suche | lunr.js (client-seitig) oder OpenCloud Search API |
| Mittel | Syntax-Highlighting | highlight.js per CDN, kein Build-Step |
| Mittel | DokuWiki-Migrationsskript | Automatische Konvertierung häufiger Syntax-Muster |
| Niedrig | PDF-Export | Einzelseiten als PDF (via Browser Print CSS) |
| Niedrig | OIDC/SSO | Falls Portal nicht ohnehin hinter Intranet-Auth liegt |
