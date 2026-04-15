```mermaid
flowchart TD
    subgraph Game Client
        A[Game Client]
    end

    subgraph Proxy Application (go-prserverproxy)
        B[UDP:27900 - ServerListProxy]
        C[UDP:29910 - AuthProxy]
        D[ServersManager]
        E[PlayerManager]
        F[API Client]
    end

    subgraph Game Server Infrastructure
        G[Game Server (BF2.exe)]
        H[Companion Python Script]
    end

    subgraph Realitymod Master Server (API)
        I[servers.realitymod.com/api/ServerInfo]
        J[servers.realitymod.com/api/auth/session]
    end

    %% Data Collection from Game Server to Proxy
    G -- "Keep-alives & basic status (UDP)" --> B
    H -- "Configuration & Player List (UDP)" --> C
    B -- "Update Server State" --> D
    C -- "Update Server State" --> D

    %% Pushing Data from Proxy to Master Server
    D -- "Periodically (30s)" --> F
    F -- "POST Server State (HTTP)" --> I

    %% Client gets server list (out of scope of proxy)
    A -- "1. Fetches Server List (HTTP)" --> I

    %% Client Authentication Flow
    A -- "2. Auth Request (UDP)" --> C
    C -- "3. Validate Session" --> F
    F -- "4. POST Auth Tokens (HTTP)" --> J
    J -- "5. Return Player Profile (HTTP)" --> F
    F -- "6. Forward Profile" --> E
    E -- "7. Apply Server Rules (e.g., Trust Level)" --> C
    C -- "8. Send OK/Deny (UDP)" --> A
    C -- "If Denied, send report (UDP)" --> H
```
