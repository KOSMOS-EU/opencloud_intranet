# OIDC-Authentifizierung mit OpenCloud

Das Portal nutzt OpenCloud als OIDC Identity Provider für die Benutzerauthentifizierung mit gruppenbasierter Autorisierung.

## Architektur

```
┌─────────┐     ┌─────────┐     ┌───────────────┐
│ Browser │────▶│ Portal  │────▶│ OpenCloud IDP │
└─────────┘     └─────────┘     └───────────────┘
                     │                   │
                     │    ◀──────────────┘
                     │    (Authorization Code)
                     ▼
              ┌─────────────┐
              │  Graph API  │
              │ /me?$expand │
              └─────────────┘
```

## Auth-Flow

1. **Unauthentifizierter Request**
   - Middleware prüft Session
   - Kein gültiges Session-Cookie → Redirect zu `/_auth/login`

2. **Login-Initiierung** (`/_auth/login`)
   - Generiert verschlüsselten State (enthält Return-URL + Nonce + Timestamp)
   - Redirect zu OpenCloud Authorization Endpoint

3. **OpenCloud Login**
   - Benutzer meldet sich an
   - OpenCloud redirected zurück mit Authorization Code

4. **Callback** (`/_auth/callback`)
   - Entschlüsselt und validiert State
   - Tauscht Code gegen Access Token
   - Holt User-Info und Gruppen via Graph API
   - Prüft Gruppenzugehörigkeit
   - Erstellt Session oder zeigt Fehlerseite

## Konfiguration

### OpenCloud-Seite

In `/data/config/opencloud.yaml` unter `idp:` einen Client hinzufügen:

```yaml
idp:
  ldap:
    bind_password: ...
  clients:
    - id: portal
      name: Intranet Portal
      trusted: true
      redirect_uris:
        - https://intranet.brandis.eu/_auth/callback
      origins:
        - https://intranet.brandis.eu
      secret: <openssl rand -hex 32>
```

**Wichtig:** Nach Änderung OpenCloud neu starten!

### Portal-Seite

**Environment-Variablen** (in `.env` oder Docker Compose):

| Variable | Beschreibung | Beispiel |
|----------|--------------|----------|
| `SESSION_SECRET` | 32+ Zeichen für Session-Verschlüsselung | `openssl rand -hex 32` |
| `OIDC_ISSUER` | OpenCloud Base-URL | `https://cloud.brandis.eu` |
| `OIDC_CLIENT_ID` | Client ID aus OpenCloud | `portal` |
| `OIDC_CLIENT_SECRET` | Client Secret aus OpenCloud | `<secret>` |

**Site-Konfiguration** (`sites.yaml`):

```yaml
sites:
  - domain: "intranet.brandis.eu"
    public_link: "..."
    site_name: "Brandis Intranet"
    auth:
      required: true
      required_groups:
        - "Intranet"
        - "Mitarbeiter"
      group_mode: "any"       # "any" = eine Gruppe reicht, "all" = alle nötig
      public_paths:
        - "/_health"
        - "/impressum"
```

## Gruppen-Abfrage

**Wichtig:** OpenCloud gibt Gruppen **nicht** im ID-Token oder Userinfo zurück!

Das Portal nutzt die Graph API:

```
GET /graph/v1.0/me?$expand=memberOf
Authorization: Bearer <access_token>
```

Response:
```json
{
  "displayName": "Admin",
  "mail": "admin@example.org",
  "memberOf": [
    {"displayName": "Intranet", "id": "..."},
    {"displayName": "Mitarbeiter", "id": "..."}
  ]
}
```

## State-Handling

Der OIDC State wird **verschlüsselt in der URL** gespeichert (nicht als Cookie).

**Warum?**
- Browser-Privacy-Features blockieren oft SameSite-Cookies bei Cross-Site-Redirects
- Verschlüsselter State ist selbst-validierend (Integrität + Zeitstempel)

**Inhalt:**
```json
{
  "n": "<random-nonce>",
  "r": "/urspruengliche/seite",
  "t": 1709912345
}
```

Verschlüsselung: AES-GCM mit Key abgeleitet aus `SESSION_SECRET`.

## Endpunkte

| Endpunkt | Methode | Beschreibung |
|----------|---------|--------------|
| `/_auth/login` | GET | Startet OIDC-Flow, Parameter: `?return=/path` |
| `/_auth/callback` | GET | OIDC Callback (von OpenCloud) |
| `/_auth/logout` | GET | Beendet Session, Redirect zu `/` |
| `/_auth/userinfo` | GET | Gibt aktuelle User-Info als JSON |

## Fehlerseiten

| Situation | Anzeige |
|-----------|---------|
| Token-Exchange fehlgeschlagen | "Anmeldung fehlgeschlagen" (z.B. bei Seiten-Reload) |
| Nicht in erforderlicher Gruppe | "Zugriff verweigert" mit Gruppenanzeige |

Beide Seiten haben `Cache-Control: no-store` Header.

## Session

- **Cookie:** `portal_session` (HttpOnly, Secure, SameSite=Lax)
- **Gültigkeit:** 7 Tage (konfigurierbar via `SESSION_MAX_AGE`)
- **Sliding:** Session wird bei Aktivität verlängert (`SESSION_SLIDING=true`)

Session-Daten:
- User ID, Email, Display Name
- Gruppen
- Access/Refresh Token
- Erstellungszeit

## Debugging

Log-Level auf `debug` setzen für detaillierte Auth-Logs:

```bash
LOG_LEVEL=debug docker compose up -d portal
docker logs opencloud-portal | grep -E 'auth|oidc|group'
```

Wichtige Log-Messages:
- `registered OIDC authentication` - OIDC Client initialisiert
- `redirecting to OIDC provider` - Login gestartet
- `graph /me raw response` - Graph API Response
- `parsed groups from graph /me` - Extrahierte Gruppen
- `user logged in` - Erfolgreicher Login
- `authorization denied` - Gruppenprüfung fehlgeschlagen
