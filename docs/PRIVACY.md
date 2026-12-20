<!-- docs/PRIVACY.md -->
<!-- What dsrnet-sentinel sends out about your connection, and the privacy switches that control it. -->
<!-- For end users; companions to the [privacy] and [geo] sections of example-config.toml. -->

# Privacy

`dsrnet-sentinel` is local-first: the daemon stores its telemetry in a SQLite
database on this machine and nothing is uploaded anywhere by the daemon itself.
The single exception is the optional geolocation lookup described here, and it
only happens when you turn it on.

## The switches

Two switches in the `[privacy]` section of `config.toml` control the lookup:

| Switch | Effect |
| --- | --- |
| `public_ip = true` | The daemon looks up the public IP of this connection and stores it, together with its ASN and organisation. |
| `geo = true` | The same lookup also keeps the city, region, country and coordinates. |

With both off (the default), no lookup is ever made, and `sentinel geo`
refuses to run. There is no implicit third state: either the daemon tracks the
public IP, or it does not look at all.

## What is sent, and to whom

Lookups are made over HTTPS to the public ipwho.is API
(`https://ipwho.is/`, or `https://ipwho.is/<ip>` for a specific address).
The request contains nothing but the IP being looked up — no account, no
identifiers, no user data besides the lookups your own configuration asks for.
Like any HTTPS request, the provider sees the IP address from which the lookup
is made and the query itself; use a different `base_url` in `[geo]` if you
prefer another endpoint. The response is rate-limited by the provider; when it
answers `429`, the daemon waits for the `Retry-After` hint and logs a warning
instead of failing.

## Redaction happens before caching

Redaction is applied **before** anything is written to the store, not when it
is read back:

- With `public_ip` only, the stored answer keeps the IP, ASN, organisation and
  connection fields. Continent, country, region, city, postal code, calling
  code, capital, coordinates, timezone and EU flag are zeroed and never reach
  the cache.
- With `geo` on, the full answer is kept and the daemon additionally records
  `geo_latitude` and `geo_longitude` samples.

Because redaction happens first, turning `geo` off later cannot resurrect
location data that was never stored, and a cache entry written while `geo` was
on is re-redacted against the current settings when it is read.

## Cache and refresh

Lookup answers are cached in the `geo_cache` table of the local store under
the key `self` (your own public IP) or the IP address itself, and expire after
`[geo] cache_ttl` (default 12 hours). The daemon refreshes its own entry every
`[geo] refresh_interval` (default 6 hours) and records a `public_ip_changed`
event when the public IP changes. Expired cache rows are deleted by the usual
retention pass. `sentinel geo` reads the cache but never writes it — only the
daemon populates the cache, so the CLI stays read-only like every other
command.

## Stored telemetry

When the lookup is on, the daemon stores `geo` samples
(`geo_info`, and `geo_latitude`/`geo_longitude` with `geo` on) in the same
SQLite store as everything else. They age out with the normal retention
settings (`[retention] metrics_max_age`). Deleting the store file deletes
every trace of the lookup history.
