# prserverproxy

UDP proxy between a Project Reality (BF2) game server and the `servers.realitymod.com` master server. It handles server-list heartbeats and player authentication.

Go implementation based on the original [realitymod/prserverproxy](https://gitlab.com/realitymod/public/prserverproxy).

## Ports

The proxy listens on two UDP ports. The game server expects them on localhost, so run the proxy on the same host.

- `27900/udp` – server list (heartbeats, server info)
- `29910/udp` – player authentication

## Requirements

- Go 1.27+, or Docker

## Build and run

```sh
make build   # linux/amd64 binary in ./bin
make run
make test
```

Docker:

```sh
docker build -t prserverproxy .
docker run --network host prserverproxy
```

## Configuration

| Option          | Default        | Description                                                              |
|-----------------|----------------|--------------------------------------------------------------------------|
| `-bindto`       | `127.0.0.1`    | Interface to listen on.                                                  |
| `-packetfilter` | `<bindto>/32`  | Only accept packets from this CIDR. Must contain the bind address.       |
| `DEBUG=true`    | unset          | Enable debug logging.                                                    |

## Known limitations

- Whitelist is currently disabled; `whitelist.txt` is not loaded and `\addwhitelist\` is a no-op.
