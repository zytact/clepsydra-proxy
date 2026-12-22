# Feature map

One file per user-facing behavior of clepsydra-proxy that verification drives. Each says how to reach it, how to drive it, and what proves it works.

| Feature | File | Entry points |
| --- | --- | --- |
| Accounts | [accounts.md](accounts.md) | `GET /v8/management/credentials`, files in the auth dir |
| Token refresh | [token-refresh.md](token-refresh.md) | The auto-refresh loop, `POST /v8/management/credentials/refresh` |
| Quota history | [quota-history.md](quota-history.md) | `GET /v8/management/quota/history`, files in `quota-history/` next to the config |
| Release sources | [release-sources.md](release-sources.md) | `GET /v8/management/server/latest-version`, the management panel download |
| 5-hour window starter | [five-hour-windows.md](five-hour-windows.md) | `keep_five_hour_window_rolling` in an auth file via `PATCH /v8/management/credentials/fields`, `oauth.providers.antigravity.cli-login-keep-five-hour-window-rolling`, the quota history poll, the account's registered models or `agy models`, `agy --print` and `agy conversations clean` |
| Antigravity CLI login | [antigravity-cli-login.md](antigravity-cli-login.md) | `agy usage --json` on the proxy's `PATH` or at agy's default install path, `GET /v8/management/credentials`, `GET /v8/management/antigravity-cli/usage`, the credential mutations, `POST /v8/management/requests/api-call` |
| Claude 5.6 models | [claude-5-6.md](claude-5-6.md) | `GET /v1/models`, `GET /v8/management/credentials/models`, `POST /v1/messages` with `claude-opus-5-6` and `claude-sonnet-5-6` |

A proof covers every entry point its feature lists.
