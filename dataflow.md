# BF2 Proxy Data Flow

```mermaid
flowchart TB
    subgraph "Game Server"
        GS[BF2 Game Server]
        PY[Python Layer]
    end
    
    subgraph "BF2 Proxy :29910 & :27900"
        AP[AuthProxy<br/>:29910 UDP]
        SLP[ServerListProxy<br/>:27900 UDP]
        SM[ServersManager]
        PM[PlayerManager]
        CC[CustomChecks]
    end
    
    subgraph "Master Server API"
        API[servers.realitymod.com]
    end
    
    subgraph "Local Files"
        WL[whitelist.txt]
        WLN[whitelistnames.txt]
    end

    %% Server Registration Flow
    PY -->|"\configuration\<br/>port\ip\license\config"| AP
    AP -->|"Store config,<br/>license, IP"| SM
    
    %% Heartbeat Flow  
    GS -->|"Type 0x08<br/>Keepalive ping"| SLP
    SLP -->|"Update timestamp"| SM
    
    %% Server Info Flow
    GS -->|"Type 0x03<br/>Properties + Players"| SLP
    SLP -->|"Parse & forward"| SM
    SM -->|"POST /api/ServerInfo<br/>Every 30s<br/>(max 10 concurrent)"| API
    
    %% Player List Updates
    PY -->|"\playerlist\<br/>port\players_json"| AP
    AP -->|"Update players"| SM
    
    %% Player Authentication Flow
    GS -->|"GameSpy encoded<br/>\auth\pid\ch\resp\ip\skey\"| AP
    AP -->|"XOR decode"| AP
    AP -->|"Check duplicate<br/>(cache 30s)"| AP
    AP -->|"Parse response:<br/>keyHash + tokens"| AP
    AP -->|"IP check (6s timeout)"| CC
    AP -->|"Hash check (6s timeout)"| CC
    AP -->|"POST /api/auth/session<br/>hash\tokens\version"| API
    API -->|"Player data:<br/>name, trust, VAC, etc"| AP
    AP -->|"Cache player<br/>(120s TTL)"| PM
    PM -->|"Check whitelist"| WL
    PM -->|"Check name whitelist"| WLN
    PM -->|"Validate:<br/>- Whitelist<br/>- Custom checks<br/>- VAC ban<br/>- Trust level"| AP
    
    %% Auth Responses
    AP -->|"GameSpy encoded<br/>\uok\ (approved)"| GS
    AP -->|"GameSpy encoded<br/>\unok\ (denied)"| GS
    AP -->|"\denied\<br/>player_data + reason"| PY
    
    %% Player Data Requests
    PY -->|"\playerdata\hash"| AP
    AP -->|"Lookup hash"| PM
    PM -->|"Return JSON:<br/>known/unknown"| PY
    
    %% Whitelist Management
    PY -->|"\addwhitelist\hash"| AP
    AP -->|"Add to whitelist"| PM
    PM -->|"Append to file"| WL
    
    %% Background Tasks
    SM -.->|"Cleanup stale servers<br/>Every 20s (>300s old)"| SM
    PM -.->|"Cleanup old players<br/>Every 120s (>120s old)"| PM
    AP -.->|"Cleanup auth cache<br/>Every 30s (>30s old)"| AP

    classDef udp fill:#e1f5ff,stroke:#0066cc
    classDef http fill:#fff4e1,stroke:#ff9900
    classDef file fill:#f0f0f0,stroke:#666
    classDef process fill:#e8f5e9,stroke:#2e7d32
    
    class GS,PY,AP,SLP udp
    class API,CC http
    class WL,WLN file
    class SM,PM process
```

## Protocol Summary

### Server Registration & Monitoring

1. **Registration** - Python layer sends `\configuration\` to AuthProxy (:29910)
   - Contains: port, IP, license key, server config JSON
   - Stored in ServersManager

2. **Heartbeats** - Game server sends type 0x08 packets to ServerListProxy (:27900)
   - Binary UDP, updates last keepalive timestamp
   - Sent every few seconds

3. **Server Info** - Game server sends type 0x03 packets to ServerListProxy (:27900)
   - Binary UDP with full properties and player list
   - Parsed and stored in ServersManager

4. **Master Server Updates** - ServersManager background task
   - POST to `/api/ServerInfo` every 30 seconds
   - Only for active servers (keepalive <80s, has license, ready, has game port)
   - Max 10 concurrent API requests

### Player Authentication

1. **Auth Request** - Game server sends GameSpy-encoded `\auth\` to AuthProxy (:29910)
   - Contains: player ID, challenge, response (72 hex chars), IP, session key
   - Response format: `keyHash(32) + clientToken(8) + validationToken(32)`

2. **Validation Flow**:
   - AuthProxy XOR-decodes with "gamespy" key
   - Checks duplicate request cache (30s TTL)
   - Runs custom IP/hash checks (6s timeout each)
   - POST to `/api/auth/session` with player tokens
   - Caches player data (120s TTL)
   - Validates against:
     - Whitelist (bypass all checks)
     - Custom checks
     - VAC ban status
     - Trust level requirement

3. **Response**:
   - **Approved**: GameSpy-encoded `\uok\` to game server
   - **Denied**: GameSpy-encoded `\unok\` to game server + `\denied\` with reason to Python layer

### Utility Flows

- **Player Data Query** - Python sends `\playerdata\hash` → returns JSON (known/unknown)
- **Whitelist Addition** - Python sends `\addwhitelist\hash` → appends to whitelist.txt
- **Player List Update** - Python sends `\playerlist\port\players_json` → updates server state

### Background Maintenance

- **Stale Server Cleanup** - Every 20s, remove servers idle >300s
- **Player Cache Cleanup** - Every 120s, remove cached players >120s old
- **Auth Cache Cleanup** - Every 30s, remove duplicate request cache >30s old

## Encoding Notes

- **GameSpy Protocol**: XOR with repeating key "gamespy" using `XorGameSpy()`
- **Auth messages**: GameSpy-encoded
- **Config/data messages**: Plaintext with backslash delimiters
- **Server info packets**: Binary format parsed by protocol layer
