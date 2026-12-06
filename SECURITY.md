# Security

Koll handles sign-in, API tokens, webhooks and uploaded files, and is meant
to be run on the open internet. Reports of security problems are welcome.

## Reporting a vulnerability

Report it privately through GitHub: on
[github.com/boivie/koll](https://github.com/boivie/koll), open the
**Security** tab and choose **Report a vulnerability**. Please do not open a
public issue for it.

Say what you found, how to reproduce it and which version (`koll version`)
or commit it affects. You will get an answer within a week.

## What counts

Anything that lets someone do what Koll should refuse them, for example:

- signing in, or using the API, as someone else; using a sign-in link or a
  token that should no longer work;
- seeing or changing a board you are not a member of;
- changing state through a request a browser can be tricked into sending
  (cross-site requests, a `GET` with side effects);
- reading or writing files outside the data directory through uploads or
  backups;
- forging or replaying a webhook signature (`X-Koll-Signature`);
- crashing or wedging the server with a single request.

Not in scope: problems that need admin access or a shell on the server
host, and a deployment without TLS in front of it.

## Supported versions

Koll is early (see the README). Fixes go into the latest release only.
