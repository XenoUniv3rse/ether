# Console import API

These routes are served under `/ether/api` and require an owner session.

## Trakt viewing progress

- `POST /viewers/{id}/trakt` includes a `progress` object on a linked account.
  It contains the direction, last check, count imported on that check,
  unmatched count, a first page of unmatched titles, and check/failure status.
- `PUT /viewers/{id}/trakt/direction` accepts `{"direction":"send"}`.
  Supported values are `send`, `receive`, and `both`. The response is the
  updated Trakt status.
- `POST /viewers/{id}/trakt/check` requests a check and returns current
  status. Poll the status endpoint for completion. The check respects an
  in-flight check and Trakt's retry cooldown.
- `GET /viewers/{id}/trakt/unmatched?offset=0` returns an array of up to 100 unmatched
  titles, starting at the requested offset.

## Provider accounts

- `POST /provider-import/preview?source=decypharr|sabnzbd|nzbget` accepts
  the source configuration as the raw request body. The body limit is 1 MiB
  and the preview limit is 64 accounts. For `source=nzbget&mode=connect`
  send a JSON body with `url`, `username`, and `password`.
- The preview returns a single-use `token` and indexed `rows` containing
  account details, masked credentials, and duplicate or validation flags.
  The token expires in five minutes, belongs to the session that generated
  it, and is held by the console node that generated it.
- `POST /provider-import/apply` accepts `{"token":"…","indexes":[0,1]}`.
  An empty selection discards the preview. The response contains indexed
  `results` with status `added`, `present` or `failed`, and a configured
  provider ID for each account added.
