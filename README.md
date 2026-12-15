# apple-business-go

[![Go Reference](https://pkg.go.dev/badge/github.com/hitoshiichikawa/apple-business-go.svg)](https://pkg.go.dev/github.com/hitoshiichikawa/apple-business-go)
[![CI](https://github.com/hitoshiichikawa/apple-business-go/actions/workflows/ci.yml/badge.svg)](https://github.com/hitoshiichikawa/apple-business-go/actions/workflows/ci.yml)
[![Go Report Card](https://goreportcard.com/badge/github.com/hitoshiichikawa/apple-business-go)](https://goreportcard.com/report/github.com/hitoshiichikawa/apple-business-go)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)

An **unofficial Go SDK for Apple Business**. A library for calling the Apple Business / School Manager API
(`api-business.apple.com` / `api-school.apple.com`). It supports OAuth2 (client_credentials + ES256 JWT)
authentication, reading devices / users / MDM servers and more, and **assigning / unassigning devices (writes)**.

> In April 2026, Apple Business Manager, Apple School Manager, and Apple Business Essentials were unified
> into a single platform, **"Apple Business"** (four pillars: device / people / **brand** / support).
> This SDK is structured around that umbrella brand, anticipating future pillars (such as brand management).

> ⚠️ This is an **unofficial SDK**. The API definitions were extracted and verified from public implementations,
> but final confirmation against Apple's official documentation is recommended before production use
> (see `docs/apple-business-api-reference.md`).

---

## Package layout (mapped to the four pillars)

```
apple-business-go/
├── applebusiness/   Core (shared foundation): Client, Config, Credentials, OAuth2/JWT, transport, pagination, errors
├── devices/         Device management: orgDevices, mdmServers, mdmDevices, mdmCommandExecutions, orgDeviceActivities, appleCareCoverage, activationLockStatus
├── blueprints/      Blueprint management: CRUD + assignment (apps/configurations/devices/users/groups)
├── configurations/  Configuration management: CRUD (CUSTOM_SETTING profiles)
├── apps/            Apps / packages (read-only): apps, packages
├── auditevents/     Audit events (read-only): auditEvents
├── people/          People management: users, userGroups
├── orgunits/        Organizational units (read-only, API 2.2): organizationalUnits
├── webhooks/        Webhooks (API 2.8): webhooks, deliveries, redelivery, ping; signature verification and notification parsing
├── brand/           Brand management (future / Apple Business Connect)
└── support/         Support (future)
```

- The service packages (`devices` / `people`) accept a `*applebusiness.Client` and operate on it.
- Authentication, retries, and pagination are centralized in the `applebusiness` core; the core stays unchanged as pillars are added.

---

## Install

```bash
go get github.com/hitoshiichikawa/apple-business-go/applebusiness
go get github.com/hitoshiichikawa/apple-business-go/devices
```

## Quickstart (read)

```go
import (
    "github.com/hitoshiichikawa/apple-business-go/applebusiness"
    "github.com/hitoshiichikawa/apple-business-go/devices"
)

pem, _ := os.ReadFile("abm_private_key.pem") // EC P-256 (.pem)

c, err := applebusiness.NewClient(applebusiness.Config{
    BaseURL: applebusiness.DefaultBusinessBaseURL, // use DefaultSchoolBaseURL for ASM
    Credentials: applebusiness.Credentials{
        ClientID:   "BUSINESSAPI.xxxxxxxx-....",
        TeamID:     "BUSINESSAPI.xxxxxxxx-....", // typically identical to client_id on AxM
        KeyID:      "xxxxxxxx-....",
        PrivateKey: pem,
        Scope:      "business.api", // auto-detected from client_id when empty
    },
})

devs, err := devices.New(c).List(context.Background(), nil) // pagination handled automatically
for _, d := range devs {
    fmt.Println(d.Attributes.SerialNumber, d.Attributes.Status)
}
```

## Quickstart (write: assign / unassign)

```go
svc := devices.New(c)
act, err := svc.Assign(ctx, serverID, []string{deviceID1, deviceID2})
// to unassign: svc.Unassign(ctx, serverID, deviceIDs)

final, err := svc.PollActivity(ctx, act.ID, 3*time.Second)
fmt.Println(final.Attributes.Status, final.Attributes.SubStatus)
```

## Quickstart (MDM migration, API 2.3+)

Migrate devices to another device management service without erasing them
(the deadline must be within 90 days):

```go
act, err := svc.AssignWithMdmMigrationDeadline(ctx, newServerID, deviceIDs, time.Now().AddDate(0, 0, 30))
// change the deadline: svc.UpdateMdmMigrationDeadline(ctx, deviceIDs, newDeadline)
// cancel:              svc.CancelMdmMigration(ctx, deviceIDs)
```

Per-device progress is exposed on `orgDevices` via `IsMdmMigrationCapable`,
`MdmMigrationStatus` (`REQUESTED`/`STARTED`/`SUCCESS`/`FAILED`), and `MdmMigrationDeadlineDateTime`.

## Quickstart (release devices, API 2.4+)

Release devices from the organization. **Destructive**: released devices are no
longer registered to the organization, their device enrollment assignments are
removed, they are unenrolled from the built-in device management service
(Apple MDM), and they are removed from Blueprints. This cannot be undone via
the API.

```go
act, err := svc.ReleaseDevices(ctx, deviceIDs)
final, err := svc.PollActivity(ctx, act.ID, 3*time.Second)
```

## Quickstart (Activation Lock status, API 2.5+)

The ID is the device's serial number; a 404 (`applebusiness.IsNotFound`) means the
organization does not manage that device.

```go
st, err := svc.ActivationLockStatus(ctx, serialNumber)
if err == nil && st.Attributes.IsLocked {
    fmt.Println("locked by", st.Attributes.LockType) // devices.ActivationLockTypeMDM or ActivationLockTypeUser
}
```

## Quickstart (filter devices, API 2.7+)

Narrow `GET /v1/orgDevices` on the server side. Multiple values in a field are
sent comma-separated, and times are sent in UTC (RFC 3339). Zero-value fields
are omitted.

```go
f := devices.DeviceFilter{
    ProductFamilies:    []string{devices.ProductFamilyIPhone, devices.ProductFamilyIPad},
    Statuses:           []string{devices.DeviceStatusAssigned},
    AddedToOrgDateTime: devices.TimeFilter{GTE: time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)},
}
devs, err := svc.ListFiltered(ctx, f, nil)

// iterate page by page instead:
for d, err := range applebusiness.ListSeq[devices.DeviceAttributes](ctx, c, "/v1/orgDevices", f.Query(nil)) {
    // ...
}
```

## Quickstart (devices enrolled in Apple MDM, API 2.9+)

Narrow `GET /v1/mdmDevices` (devices enrolled in Apple's built-in device management
service) and read a device's installed apps. `installedAppCount` / `installedApps` are
returned only when requested, which the filter option and method below do for you.

```go
f := devices.MdmDeviceFilter{
    Platforms:                []string{devices.PlatformIOS},
    BundleIDs:                []string{"com.example.notes"}, // devices that have this app
    IncludeInstalledAppCount: true,
}
devs, err := svc.ListMdmDevicesFiltered(ctx, f, nil)

detail, err := svc.MdmDeviceDetailsWithInstalledApps(ctx, devs[0].ID) // ID is the serial number
for _, app := range detail.Attributes.InstalledApps {
    fmt.Println(app.BundleID, app.AppVersion, app.UpdateAvailable)
}
```

> [!WARNING]
> On a real tenant, filters on values the device reports (`IsSupervised`, `OSVersion`,
> `LastCheckIn`, `DeviceCapacityInBytes`, ...) matched only devices that had checked in
> recently, so do not treat those results as complete. A model identifier such as
> `iPhone14,4` contains a comma and did not match with `Models`. See
> [`docs/apple-business-api-datatypes.md`](./docs/apple-business-api-datatypes.md).

`storageFreeCapacity` / `storageTotalCapacity` (gigabytes) are deprecated by Apple in API 2.9;
use `AvailableDeviceCapacityInBytes` / `DeviceCapacityInBytes`.

## Quickstart (device management commands, API 2.9+)

Send a command to devices enrolled in Apple's built-in device management service,
then wait until every targeted device has responded.

> [!CAUTION]
> Commands act on real devices, and some cannot be undone: `MdmCommandEraseDevice`
> erases all content and settings, and `MdmCommandClearPasscode` removes the passcode.
> Restrict who can send commands in your application and keep an audit log.

```go
exec, err := svc.ExecuteMdmCommand(ctx, devices.ExecuteMdmCommandInput{
    CommandType:   devices.MdmCommandEnableLostMode,
    SerialNumbers: []string{serialNumber}, // 1 to 100
    Params:        &devices.MdmCommandParams{Message: "Please return this device", PhoneNumber: "1-800-555-0199"},
})
if err != nil {
    return err // errors.Is(err, devices.ErrInvalidMdmCommand): rejected before sending
}
if exec.Attributes.DevicesAccepted == 0 { // every target rejected: the ID is empty, nothing to wait for
    return fmt.Errorf("no device accepted the command (rejected: %d)", exec.Attributes.DevicesRejected)
}

ctx, cancel := context.WithTimeout(ctx, 10*time.Minute) // an offline device does not respond until it connects
defer cancel()
final, err := svc.PollMdmCommandExecution(ctx, exec.ID, 0) // 0 = every 10 seconds
if final != nil { // the last state, even when err is ctx.Err()
    for _, d := range final.Attributes.PerDeviceStatus {
        fmt.Println(d.SerialNumber, d.Status) // e.g. "ACKNOWLEDGED"; compare with strings.EqualFold
    }
}
```

- Before sending, the input is checked against the constraints Apple documents (1 to 100
  non-empty serial numbers; `ENABLE_LOST_MODE` needs `Message` or `PhoneNumber`).
- The POST is retried only on 429. On a 5xx or network error the command may still have
  been accepted, and the API cannot list executions: check the device with
  `MdmDeviceDetails` (`LostModeStatus`, `LastEnrollment`, ...) before sending again.
- `PollMdmCommandExecution` stops when `StatusSummary.Pending` reaches 0 or the execution
  reports an `Error`. When ctx ends it returns the last state it got with `ctx.Err()`.
  An offline device keeps `Pending` above 0, so always set a deadline.
- In a real tenant an erased device never reported a response (`ERASE_DEVICE` stayed
  `PENDING` for 40 minutes, also after the device enrolled again), so check the device
  instead of waiting. `MdmDeviceDetails` returned 404 within a second of the erase being
  accepted, and returned the device again after it enrolled again, with a newer
  `LastEnrollment`. `DeviceEraseStatus` stayed `NOT_ERASED`. Enrolling again needs
  someone to go through Setup Assistant, and Apple Business may hold the device for an
  administrator to approve before the details return.
- Several details are not documented by Apple (for example the possible
  `PerDeviceStatus.Status` values and how rejected devices are counted); see
  [`docs/apple-business-api-reference.md`](./docs/apple-business-api-reference.md) §3.7.

## Quickstart (webhooks, API 2.8+)

Register the HTTPS URL that Apple notifies when a device changes. Apple signs each
notification with the secret (HMAC-SHA256 in the `x-apple-signature` header). The
API never returns the secret, so store it yourself. Receiving the notifications is
up to your application.

```go
svc := webhooks.New(c)
wh, err := svc.Create(ctx, webhooks.CreateInput{
    Name:       "device-sync",
    URL:        "https://example.com/apple-business/webhook",
    Secret:     secret,
    EventTypes: []string{webhooks.EventTypeOrgDeviceAttributeChanged},
    Enabled:    true,
})
_, err = svc.Ping(ctx, wh.ID) // Apple sends a test notification to the URL
// the creation-time range is required; a zero end means now
list, err := svc.Deliveries(ctx, wh.ID, time.Now().Add(-time.Hour), time.Time{}, webhooks.DeliveryFilter{IncludeEvents: true}, nil)
// after fixing a failed delivery: svc.Redeliver(ctx, list.Deliveries[0].ID)
```

In the HTTP handler that receives the notifications, verify the signature and
parse the body (the package does not run a server). The signature covers the
body only and has no timestamp, so drop duplicates by the notification ID where
it is set (the ping payload has none).

```go
body, err := webhooks.VerifyRequest(r, secret, 0) // reads up to 1 MiB, checks x-apple-signature
if err != nil {
    http.Error(w, "invalid signature", http.StatusUnauthorized)
    return
}
n, err := webhooks.ParseNotification(body)
if err == nil && n.Type == webhooks.NotificationOrgDeviceAttributeChanged {
    var a webhooks.DeviceChanged
    _ = n.DecodeAttributes(&a) // a.OrgDeviceSerialNumber; re-read the device with devices.Get
}
```

Runnable samples live in [`examples/`](./examples) (`list-devices`, `assign-devices`, `smoke-test`, `dump-all`, `write-test`).
For a connectivity check use [`smoke-test`](./examples/smoke-test); to dump every read endpoint use [`dump-all`](./examples/dump-all).

## Quickstart (audit events)

```go
// /v1/auditEvents requires filter[startTimestamp]; use ListRange for a time range
events, _ := auditevents.New(c).ListRange(ctx, time.Now().AddDate(0, 0, -7), time.Now(), nil)
for _, ev := range events {
    a := ev.Attributes // common fields: a.Type, a.ActorID, a.EventDateTime ...
    if a.Type == auditevents.TypeDeviceAssignedToServer {
        var d auditevents.DeviceAssignedToServer
        _ = a.Payload(&d) // d.SerialNumber, d.TargetServerName
    }
}

// Filter by one event type (API 2.6 added 17 types, e.g. ROLE_UPDATED / IDP_CREATED / DOMAIN_FEDERATION_ENABLED)
q := url.Values{"filter[type]": {auditevents.TypeRoleUpdated}}
events, _ = auditevents.New(c).ListRange(ctx, start, end, q)
var r auditevents.RoleUpdated // r.PrivilegesAdded / r.PrivilegesRemoved
```

---

## Authentication

Issue credentials in the Apple Business / School Manager portal (Organization Administrator only).

| Item | Description |
|---|---|
| `client_id` | e.g. `BUSINESSAPI.<uuid>` |
| `key_id` | the `kid` in the JWT header |
| `team_id` | issuer (typically identical to `client_id` on AxM) |
| private key | `.pem` (EC P-256 / for ES256) |

Generate a JWT client assertion signed with ES256 and exchange it at
`POST https://account.apple.com/auth/oauth2/token` with `grant_type=client_credentials`.
The `scope` is `business.api` / `school.api`. Access tokens are valid for one hour.

> [!IMPORTANT]
> **Create one `Client` per credential and reuse it. Do not call `NewClient` on every
> request / API call.**
>
> A `Client` caches its OAuth access token internally via `oauth2.ReuseTokenSource`, but
> only for the lifetime of that single `Client` instance. If you build a new `Client` for
> each API call, **you mint a fresh access token every time**. Under bursty load (e.g. a UI
> that fetches several resources back-to-back), the token endpoint
> `POST https://account.apple.com/auth/oauth2/token` starts returning
> **`429 invalid_request "Too many requests"`**, which then makes the API call itself fail.
>
> This failure is returned as an `*applebusiness.TokenError`, wrapped in `*url.Error` for API
> calls (`Get ".../v1/...": applebusiness oauth: token failed (429): ...`). It is **not** an
> `*applebusiness.APIError`, but `applebusiness.IsRateLimited(err)` matches it, and
> `errors.As(err, &tokErr)` gives the status, the OAuth `error` / `error_description`, the headers
> and `RetryAfter`. Token-endpoint `429` / `5xx` are retried within the client's retry count for
> every method, POST included, because the API request has not been sent yet; other token errors
> such as `invalid_client` are returned at once and reported by `applebusiness.IsUnauthorized`.
> Retrying does not remove the cause, though — reuse the `Client`.
>
> Mitigations:
> - **Long-lived processes: create the `Client` once and share it** (simplest and safest).
> - With multiple credentials, **cache one `Client` per credential** and reuse it.
> - If you must avoid keeping the decrypted private key resident in memory, do not cache the
>   whole `Client`; instead **cache one `applebusiness.NewTokenSource` per credential** and pass
>   it to every `Client` with `WithTokenSource` (see below).

### Reusing tokens without keeping the private key

`NewTokenSource` builds a token source from a function that returns `Credentials`. The function
is called only when a new access token is needed (the first call, then ≈ once per hour), and the
`Credentials` it returns — including the private key — are used for that token request and not
kept, so the key can stay encrypted at rest and be decrypted just for that call. Tokens are reused
until shortly before they expire, and concurrent refreshes collapse into a single token request.

```go
// Create once per credential (e.g. per tenant), cache it, and share it across Clients.
ts := applebusiness.NewTokenSource(func() (applebusiness.Credentials, error) {
    pem, err := decryptPrivateKey() // runs only on refresh
    if err != nil {
        return applebusiness.Credentials{}, err
    }
    return applebusiness.Credentials{ClientID: clientID, KeyID: keyID, PrivateKey: pem}, nil
})

c, err := applebusiness.NewClient(
    applebusiness.Config{BaseURL: applebusiness.DefaultBusinessBaseURL},
    applebusiness.WithTokenSource(ts),
)
```

- A different `KeyID` / `PrivateKey` returned on a later call (key rotation) is used from the next refresh.
- `oauth2.TokenSource.Token` has no context, so the function cannot receive one: put your own timeout
  inside it if it calls a KMS or another service. The token request uses the HTTP client's timeout.
- Only `WithTokenURL` and `WithHTTPClient` apply to `NewTokenSource`; other options are ignored.
- `Token` returns an error without calling the token endpoint when the function is nil, fails
  (wrapped, so `errors.Is` works) or returns incomplete credentials; a rejection by the token
  endpoint is a `*TokenError`.

To bring your own token lifecycle entirely, inject any `oauth2.TokenSource` with `WithTokenSource`.
When provided, `Credentials` are optional and the SDK uses your source as-is:

```go
c, err := applebusiness.NewClient(
    applebusiness.Config{BaseURL: applebusiness.DefaultBusinessBaseURL},
    applebusiness.WithTokenSource(myTokenSource), // no Credentials required
)
```

---

## Retries and rate limits

A `Client` retries `429` / `5xx` responses with exponential backoff (0.5s, 1s, 2s, ... capped at 16s),
waiting for `Retry-After` instead when the server sends one (delay-seconds or HTTP-date).
POST is retried only on `429`: a `5xx` or network error after a POST may mean the write was already
committed.

| Setting | Retries |
|---|---|
| Default (`Config.MaxRetries` is 0, no option) | up to 4 |
| `Config.MaxRetries` = n > 0, or `WithMaxRetries(n)` | up to n |
| `Config.MaxRetries` < 0, or `WithMaxRetries(0)` | none — every request is sent exactly once |

`WithMaxRetries` takes precedence over `Config.MaxRetries`.

If you rate-limit above the SDK (e.g. a job queue that pauses on `429`), disable retries so they are not
doubled, and use the returned `*applebusiness.APIError`. For `429` / `5xx` it describes the last response:
status, decoded body (`Errors` / `RawBody`), `Header`, and the parsed `RetryAfter`.

```go
c, err := applebusiness.NewClient(cfg, applebusiness.WithMaxRetries(0))
// ... call an API ...
var apiErr *applebusiness.APIError
if applebusiness.IsRateLimited(err) && errors.As(err, &apiErr) {
    wait := apiErr.RetryAfter // 0 when the server sent no Retry-After: fall back to your own backoff
    _ = wait
}
```

> [!NOTE]
> Apple does not document whether rate-limited responses carry `Retry-After`, so always have a fallback
> backoff. A `429` from the **token endpoint** is an `*applebusiness.TokenError`, not an `*APIError`;
> `IsRateLimited` matches both (see [Authentication](#authentication)).

---

## Supported endpoints

| Package | Methods | API |
|---|---|---|
| `devices` | `List` / `Get` | `/v1/orgDevices`, `/v1/orgDevices/{id}` |
| `devices` | `ListFiltered` (`DeviceFilter`) | `/v1/orgDevices` with `filter[...]` (API 2.7+) |
| `devices` | `AssignedServer` / `AppleCareCoverage` / `ActivationLockStatus` | `/v1/orgDevices/{id}/assignedServer`, `.../appleCareCoverage`, `.../activationLockStatus` (API 2.5+) |
| `devices` | `ListMdmServers` / `GetMdmServer` / `CreateMdmServer` / `UpdateMdmServer` / `DeleteMdmServer` / `MdmServerDevices` | `/v1/mdmServers(/{id})`, `/v1/mdmServers/{id}/relationships/devices` (CRUD: API 2.1+) |
| `devices` | `ListMdmDevices` / `MdmDeviceDetails` | `/v1/mdmDevices`, `/v1/mdmDevices/{id}/details` |
| `devices` | `ListMdmDevicesFiltered` (`MdmDeviceFilter`) / `MdmDeviceDetailsWithInstalledApps` | `/v1/mdmDevices` with `filter[...]`, `/v1/mdmDevices/{id}/details` with `installedApps` (API 2.9+) |
| `devices` | `ExecuteMdmCommand` / `GetMdmCommandExecution` / `PollMdmCommandExecution` | `/v1/mdmCommandExecutions(/{id})` (device management commands: API 2.9+) |
| `devices` | `Assign` / `Unassign` / `GetActivity` / `PollActivity` | `/v1/orgDeviceActivities(/{id})` |
| `devices` | `AssignWithMdmMigrationDeadline` / `UpdateMdmMigrationDeadline` / `CancelMdmMigration` | `/v1/orgDeviceActivities` (MDM migration: API 2.3+) |
| `devices` | `ReleaseDevices` | `/v1/orgDeviceActivities` (release: API 2.4+) |
| `people` | `ListUsers` / `GetUser` | `/v1/users`, `/v1/users/{id}` |
| `people` | `ListUserGroups` / `GetUserGroup` / `GroupMembers` | `/v1/userGroups(/{id})(/relationships/users)` |
| `orgunits` | `List` / `Get` / `Members` | `/v1/organizationalUnits(/{id})(/relationships/users)` (API 2.2+) |
| `blueprints` | `List` / `Get` / `Create` / `Update` / `Delete` / `AddTo` / `RemoveFrom` / `RelationshipIDs` | `/v1/blueprints(/{id})(/relationships/{rel})` |
| `configurations` | `List` / `Get` / `Create` / `Update` / `Delete` | `/v1/configurations(/{id})` |
| `apps` | `ListApps` / `GetApp` / `ListPackages` / `GetPackage` | `/v1/apps(/{id})`, `/v1/packages(/{id})` |
| `auditevents` | `List` / `ListRange` | `/v1/auditEvents` (requires `filter[startTimestamp]`; all 53 event types of API 2.8 as `Type*` constants) |
| `webhooks` | `List` / `Get` / `Create` / `Update` / `Delete` / `Deliveries` / `Redeliver` / `Ping` | `/v1/webhooks(/{id})`, `/v1/webhooks/{id}/deliveries`, `/v1/webhookDeliveries`, `/v1/webhookPings` (API 2.8+) |
| `webhooks` | `VerifySignature` / `VerifyRequest` / `ParseNotification` | receiving notifications: `x-apple-signature` (HMAC-SHA256) and the notification body (no HTTP calls) |

The primary source for fields and enum values is [`docs/apple-business-api-datatypes.md`](./docs/apple-business-api-datatypes.md);
endpoint details are in [`docs/apple-business-api-reference.md`](./docs/apple-business-api-reference.md).

---

## Status / roadmap

- [x] Core (OAuth2 / retries / pagination)
- [x] `devices` (read + assign/unassign)
- [x] `people` (users / userGroups)
- [x] `apps` (apps / packages) / `auditevents` (auditEvents): implemented (read-only); fields match the official spec
- [x] `blueprints` / `configurations` (built-in device management): implemented (CRUD + assignment); spec confirmed and write paths verified against the live API
- [x] All resource `Attributes`, enum values, and the audit model confirmed against the official DocC ([`docs/apple-business-api-datatypes.md`](./docs/apple-business-api-datatypes.md))
- [x] Functional options (`WithBaseURL`/`WithTokenURL`/`WithMaxRetries`/`WithUserAgent`/`WithHTTPClient`/`WithTokenSource`)
- [x] `NewTokenSource`: share one access token per credential across Clients without keeping the private key in memory (see [Reusing tokens without keeping the private key](#reusing-tokens-without-keeping-the-private-key))
- [x] Typed error predicates (`IsNotFound`/`IsRateLimited`/`IsUnauthorized`/`IsForbidden`/`IsConflict`)
- [x] `ListSeq` (lazy paging via Go 1.23 range-over-func)
- [x] Unit tests (`httptest`) for all packages / CHANGELOG / golangci-lint / CI (gofmt, vet, build, test -race, lint)
- [x] Idempotency review of write retries: POST is retried only on 429; 5xx / network errors on POST return immediately (other methods retry on 429/5xx as before)
- [x] Retry control for callers that rate-limit themselves: `WithMaxRetries(0)` disables retries; `APIError` keeps `Header` / `RetryAfter` / body for 429 and 5xx (see [Retries and rate limits](#retries-and-rate-limits))
- [ ] `brand` / `support` packages (future; `brand` has no public API spec yet — see [`ROADMAP.md`](./ROADMAP.md))

---

## Development

Go 1.23+ (uses `ListSeq`'s range-over-func).

```bash
go mod tidy
go build ./...
go vet ./...
gofmt -l .              # confirm no diff
golangci-lint run ./...
go test -race ./...
```

---

## Credits

The API definitions and authentication flow were implemented independently, with reference to the following
public projects (no code was copied directly):

- [`micromdm/nanoaxm`](https://github.com/micromdm/nanoaxm) (Go)
- [`neilmartin83/terraform-provider-axm`](https://github.com/neilmartin83/terraform-provider-axm) (Go)
- and others such as `rodchristiansen/asbmutil` (Swift), `EUCTechTopics/PSABM` (PowerShell)

## License

[MIT](./LICENSE). Apple, Apple Business, Apple Business Manager, and Apple School Manager are trademarks of
Apple Inc. This is an unofficial project, not affiliated with Apple.
