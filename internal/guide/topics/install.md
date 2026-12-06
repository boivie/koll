# Installing the CLI

The CLI is the `koll` binary, the same one that runs the server.

- This server: Koll {{server_version}}.
- The oldest koll it accepts: {{min_client_version}}. An older koll is
  refused (`client_too_old`) and told where to get a newer one, since this
  guide may describe commands an older koll lacks. `koll version` prints
  yours.

To get one that matches the server, take the build for your system (linux,
darwin or windows; amd64 or arm64) and put `koll` on your `PATH`:

    {{install}}

Then tell it which server to use and who you are, with an API token from an
admin of the server:

```
export KOLL_URL={{public_url}}
export KOLL_TOKEN=koll_…
koll whoami
```

or save both once in your config file (the token is read from `--token`, or
from stdin when left out):

```
koll login {{public_url}}
```

`KOLL_URL` and `KOLL_TOKEN` win over the saved file.
