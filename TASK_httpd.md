# TASK: OpenCloud Intranet Portal (httpd)

## Ziel

Ein Go-basierter Webserver, der Markdown-Inhalte aus OpenCloud-Spaces als HTML-Wiki rendert.

## Kernfeatures

1. **Multi-Domain Support**
   - Eine Instanz bedient mehrere Domains
   - Jede Domain ist einem OpenCloud-Space zugeordnet
   - Konfiguration via `sites.yaml`

2. **Read-Only Präsentation**
   - Kein eigener Datenspeicher
   - Liest Markdown via WebDAV aus OpenCloud
   - Rendert zu HTML mit goldmark

3. **Custom Tags** (DokuWiki-inspiriert)
   - `[[directory:/pfad]]` - Verzeichnis-Listing
   - `[[children]]` - Unterseiten
   - `[[tagged:name]]` - Tag-Suche
   - `[[img:/pfad w=400]]` - Bild mit Resize
   - `[[toc]]` - Inhaltsverzeichnis
   - `[[info]]`, `[[warning]]`, `[[tip]]`, `[[danger]]` - Callout-Boxen
   - `[[badge text="..." color="..."]]`
   - `[[link:/pfad]]`

4. **Caching**
   - ETag-basierter Content-Cache
   - Tree-Cache für Navigation (TTL)
   - Bild-Cache mit Transformation

5. **Bild-Proxy**
   - Transformation: `?w=400&h=300&fit=cover`
   - Go stdlib (image/jpeg, image/png, image/gif)

6. **Security**
   - IP-Allowlist (CIDR-Support)
   - Service-Account für WebDAV

## Konfiguration

### Umgebungsvariablen

| Variable | Default | Beschreibung |
|----------|---------|--------------|
| `PORT` | 8080 | HTTP-Port |
| `SITES_CONFIG` | ./sites.yaml | Pfad zur Site-Konfiguration |
| `OC_BASE_URL` | https://cloud.brandis.eu | OpenCloud URL |
| `ALLOWED_IPS` | - | IP/CIDR Allowlist (leer = alle) |
| `CACHE_TTL_SEC` | 60 | Tree-Cache TTL |
| `REFRESH_TOKEN` | - | Token für POST /_refresh |

### sites.yaml (Public Link basiert)

```yaml
sites:
  - domain: "localhost"
    public_link: "abcDEF123example"
    site_name: "Brandis Intranet"
    site_subtitle: "Development"

  - domain: "intranet.brandis.eu"
    public_link: "abcDEF123example"
    site_name: "Brandis Intranet"
    site_subtitle: "Wissen für alle"
    logo_url: "/static/logo.png"
    footer_html: "<p>&copy; 2025 Brandis</p>"
```

**Vorteile von Public Links:**
- Sofort widerrufbar (Sicherheit)
- Keine Service-Account Credentials nötig
- WebDAV-Zugriff (PROPFIND, GET, ETags) funktioniert

## HTTP-Endpunkte

| Methode | Pfad | Beschreibung |
|---------|------|--------------|
| GET | `/` | Startseite (index.md) |
| GET | `/<pfad>` | Wiki-Seite |
| GET | `/_media/<pfad>` | Bild-Proxy |
| GET | `/_sitemap.xml` | XML-Sitemap |
| GET | `/_health` | Health-Check |
| POST | `/_refresh` | Cache invalidieren |
| GET | `/static/*` | Statische Assets |

## Technologie

- **Sprache:** Go 1.22+
- **Router:** chi/v5
- **Markdown:** goldmark (GFM)
- **Logging:** zerolog
- **CLI:** urfave/cli
- **Frontend:** KaTeX (CDN), minimales JS

## Template-System

Go `html/template` mit:
- Header/Footer/Sidebar
- Navigation aus Tree-Cache
- Breadcrumbs
- Responsive CSS
- KaTeX für Mathe

## Deployment

### Lokal

```bash
# Binary
go build -o portal ./cmd/portal
./portal server

# Docker
docker build -t opencloud-httpd .
docker run -p 8080:8080 --env-file .env opencloud-httpd
```

### Produktion (cloud.brandis.eu)

**Server:** `root@cloud.brandis.eu`
**Pfad:** `/data/opencloud_httpd` (analog zu opencloud_classes)
**Compose:** Integration in `/data/opencloud_full/docker-compose.yml`

```yaml
# In /data/opencloud_full/docker-compose.yml ergänzen:
services:
  portal:
    build: /data/opencloud_httpd
    # oder: image: ghcr.io/nuTechnologies/opencloud_httpd:latest
    restart: unless-stopped
    ports:
      - "8080:8080"
    env_file:
      - /data/opencloud_httpd/.env
    volumes:
      - /data/opencloud_httpd/sites.yaml:/app/sites.yaml:ro
      - /data/opencloud_httpd/static:/app/static:ro
      - /data/opencloud_httpd/templates:/app/templates:ro
    networks:
      - opencloud
    labels:
      - "traefik.enable=true"
      - "traefik.http.routers.portal.rule=Host(`intranet.brandis.eu`)"
      - "traefik.http.routers.portal.tls=true"
      - "traefik.http.routers.portal.tls.certresolver=letsencrypt"
```

### Deployment-Workflow (analog opencloud_classes)

```bash
# deploy.sh (wie bei opencloud_classes)
./deploy.sh           # Full deploy (sync + build + restart)
./deploy.sh sync      # Only sync code
./deploy.sh build     # Only build container
./deploy.sh restart   # Only restart container
./deploy.sh logs      # Show container logs
./deploy.sh status    # Show container status
```

**Konfiguration in deploy.sh:**
```bash
REMOTE_HOST="root@cloud.brandis.eu"
REMOTE_DIR="/data/opencloud_httpd"
REMOTE_COMPOSE_DIR="/data/opencloud_full"
CONTAINER_NAME="opencloud-portal"
SERVICE_URL="https://intranet.brandis.eu"
```

**Sync via rsync:**
```bash
rsync -avz --delete \
    "./" \
    "${REMOTE_HOST}:${REMOTE_DIR}/" \
    --exclude '.git' \
    --exclude 'bin/'
```

## Beispiel-Intranet-Space (OpenCloud)

Beispielstruktur im OpenCloud-Space zum Testen:

```
Intranet-Space/
├── index.md                    # Startseite
├── media/
│   ├── logo.png
│   ├── team.jpg
│   └── organigramm.png
├── it/
│   ├── index.md                # IT-Übersicht
│   ├── vpn.md                  # VPN-Anleitung
│   └── hardware.md             # Hardware-Bestellung
├── hr/
│   ├── index.md
│   └── onboarding.md
└── projekte/
    ├── index.md
    └── projekt-alpha.md
```

### Beispiel: index.md (Startseite)

```markdown
---
title: Willkommen im Intranet
description: Das zentrale Wissensportal für alle Mitarbeiter
tags: [start, übersicht]
---

# Willkommen im Intranet

[[img:/media/logo.png w=200 align=right]]

Hier findest du alle wichtigen Informationen rund um unser Unternehmen.

[[info title="Neu hier?" Schau dir unsere Onboarding-Seite an: [[link:/hr/onboarding]]]]

## Bereiche

[[children style="cards"]]

## Neueste Anleitungen

[[tagged:anleitung]]
```

### Beispiel: it/vpn.md

```markdown
---
title: VPN Einrichtung
description: Schritt-für-Schritt-Anleitung für Windows und macOS
tags: [it, netzwerk, anleitung, vpn]
author: Max Mustermann
date: 2025-01-15
---

# VPN Einrichtung

[[toc]]

## Voraussetzungen

[[warning Stelle sicher, dass du Admin-Rechte auf deinem Rechner hast.]]

- Aktuelles Betriebssystem (Windows 10+ oder macOS 12+)
- Internetzugang

## Windows

### Schritt 1: Client herunterladen

Lade den VPN-Client von der IT-Seite herunter.

[[img:/media/vpn-download.png w=600 caption="Download-Seite"]]

### Schritt 2: Installation

1. Führe die .exe Datei aus
2. Folge dem Installationsassistenten
3. Starte den Rechner neu

[[tip Mit der Tastenkombination `Win+R` kannst du die Ausführen-Box öffnen.]]

## macOS

...

## Fehlerbehebung

[[danger title="Verbindung fehlgeschlagen" Prüfe zuerst deine Internetverbindung und stelle sicher, dass keine Firewall den VPN-Port blockiert.]]

## Support

Bei Problemen wende dich an: [[badge text="IT-Support" color="blue"]] it-support@example.com
```

### Beispiel: projekte/index.md

```markdown
---
title: Projekte
description: Übersicht aller laufenden Projekte
tags: [projekte]
---

# Projekte

## Aktive Projekte

[[directory:/projekte filter="tag:aktiv" style="cards"]]

## Alle Projekte

[[children]]
```

## Referenz

Siehe `IDEA.md` für vollständige Spezifikation.
