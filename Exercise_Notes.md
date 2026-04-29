# CLN Technical Leadership Exercise

## 1. Design Note + Kiosk Config API Proposal

### 1.1 How operator config is stored, versioned, and exposed to kiosks

Operator configuration should be stored in a database. This gives us transactional consistency and protects against race conditions when multiple changes are made through the web portal.

Each operator config record should include the actual touchscreen configuration data, plus metadata such as:

- `operator_id`
- `config_version`
- `created_at`
- `language`
- `theme`

These fields should be stored with the operator profile and retrieved via SQL when generating `config.json`. Depending on the overall database architecture, the actual config fields could also live in a dedicated config table. Example fields include:

- `organization`
- `contact`
- `pages`

The touchscreen `config.json` schema should remain unchanged for this prototype. Therefore, versioning should primarily live outside of the touchscreen config JSON itself. The kiosk receives the version as part of an envelope response that wraps the actual config content.

Example envelope approach:

```json
{
  "configVersion": 18,
  "configHash": "sha256:abc123def456",
  "config": {
    "organization": {},
    "language": {},
    "contact": {},
    "theme": {},
    "pages": {}
  }
}
```

The kiosk should compare its locally stored config version with the latest config version returned by a lightweight updates endpoint. If the local version is already current, the kiosk skips the config download. If the server reports a newer version, the kiosk fetches the latest config envelope.

This reduces unnecessary data transfer and prevents rewriting the local config file when nothing has changed.

> Note: Adding a version field directly into the config JSON could be convenient for future clients, and well-written clients should ignore unknown fields. However, because the exercise explicitly says not to change the touchscreen schema for the prototype, the prototype keeps versioning in the envelope response described above.

### 1.2 How a kiosk identifies and authenticates itself

The kiosk should identify itself using the local `LockerServer3` identification endpoint. This endpoint already provides a `locationCode`, which can be used to map the kiosk to the corresponding location in the backend.

The exercise does not make clear whether `locationCode` is tamper-resistant. Therefore, I assume for this challenge that the `localhost:8100/identification` endpoint is secured by a hardware-protected secret or a comparable local trust mechanism.

For authentication, the kiosk should rely on a hardware-backed secret, ideally the same trust anchor used to protect the identification endpoint. Each production kiosk should include a hardware module, for example a TPM (Trusted Platform Module), secure element, or comparable device, that contains a non-exportable secret protected against copying and manipulation.

The authentication flow should be:

1. The kiosk reads its local identity from `LockerServer3`.
2. The kiosk proves access to the hardware-backed secret to the backend.
3. The backend validates this proof and maps the hardware identity to the owning operator.
4. The backend issues a short-lived JWT session token, for example valid for about 30 minutes. This JWT contains the `operator_id`.
5. Normal API communication then happens over HTTPS using this session token as a bearer token.

The backend determines which operator is making the request by validating the JWT signature and reading the `operator_id` claim from the token. Because the token is sent with every backend request, the kiosk does not need to send the operator ID as a separate request parameter.

The kiosk/location identity should remain separate from the operator session. For this prototype, it is read locally from `LockerServer3`and validated against the returned config location instead of being used as an additional JWT claim.

The session token is temporary and can be revoked or allowed to expire quickly. The real trust anchor is the hardware-backed secret, not the token itself.

This avoids relying on a long-lived token stored on the Raspberry Pi SD card. If the SD card were copied, an attacker should still not be able to impersonate the kiosk because they would not have access to the hardware module and therefore could not obtain new valid session tokens.

If the hardware module is missing, the secret cannot be accessed, or the backend cannot validate the kiosk proof, the kiosk should enter offline or maintenance mode and stop normal operation.

### 1.3 How operator/kiosk tenancy should be modeled

The document states that one operator may have multiple kiosks. This should be modeled as a one-to-many relationship in the database:

```text
Operator 1 -> N Kiosks
```

The foreign key should live on the kiosk record, not on the operator record:

```text
operators.id <- kiosks.operator_id
```

Each kiosk record belongs to exactly one operator via `kiosks.operator_id` and contains its location identity, such as `locationCode`. The `locationCode` is used to identify the physical or logical kiosk location, while the operator record represents the customer or organization.

The commercial subscription relationship should live at the operator level, not at the individual kiosk level. From a business perspective, the operator is the contract and payment entity. If an operator has ten kiosks, they should generally be treated as one account in good standing or not in good standing, rather than allowing partial payment for individual kiosks.

If payment or subscription status is invalid, the backend can mark the operator account as inactive or restricted, which then affects all kiosks belonging to that operator. This avoids confusing cases where some kiosks are paid and others are not, and it keeps operational behavior predictable.

During every session, the server should validate the subscription status. Alternatively, subscription status could be checked at defined intervals, such as once per day. If validation fails, the response should clearly tell the kiosk what state to enter. The server should also send a warning to the customer and/or CLN about the related payment problem. There could also be a grace period where the system accepts an unresolved subscription status before telling the kiosk to stop working.

### 1.4 How the kiosk determines whether its local config is current

There are two possible approaches.

#### Option A: Version outside the config JSON

The local touchscreen config JSON remains unchanged. The kiosk stores the currently installed config version separately, either in a small local state file or a local database.

On each update check, the kiosk calls the updates endpoint and compares the returned `latestVersion` with its locally stored config version. If the local version is already current, the kiosk does not call the config endpoint. If the server reports a newer version, the kiosk fetches the latest config envelope containing the config, version, and hash.

I would not rely on timestamps on the config file because the Raspberry Pi may have the wrong time. Raspberry Pi 5 can use a real-time clock module, but if the battery is dead and the device restarts, the time could still be wrong.

#### Option B: Version inside the config JSON

The version could also be written directly into the config JSON. The kiosk would read the local config file, extract the version, and compare it with the version returned by the updates endpoint. This would reduce the risk of a separate state file or database drifting out of sync with the config.

In a well-designed client, unknown fields should be ignored. However, because the prototype requirements say not to change the config schema, this option cannot be used.

In both cases, the kiosk can use the local version and the server's latest reported version to decide whether it needs to download a new config.

### 1.5 How config changes saved in the web portal eventually reach deployed kiosks

Config changes should reach kiosks through a pull-based update process.

A scheduled job on the kiosk, for example cron, systemd timer, or a small service loop, regularly calls the remote update API. For this prototype, the update system only needs to fetch operator config. However, the structure should be designed so that the same update mechanism could later also support other update types, such as firmware, kiosk UI bundles, or controller updates.

A reasonable default interval is once per day, ideally during off-hours or at night, so normal kiosk operation is not interrupted.

The update flow should be:

1. Kiosk reads local identity from `LockerServer3`.
2. Kiosk reads local config version from state.
3. Kiosk calls the remote updates API.
4. Kiosk compares the returned latest config version with the local version.
5. If no newer config is available, the kiosk stops without downloading the config.
6. If a newer config is available, the kiosk fetches the latest config envelope.
7. Kiosk validates the response, hash, required fields, and expected location identity.
8. Kiosk writes the config atomically and stores the new local config version.

During a larger update, the kiosk should show a short message such as "temporarily unavailable" and only switch to the new version after validation succeeds. For config-only updates, downtime may not be necessary if the UI can reload the config safely.

### 1.6 How the system behaves when kiosks are offline, unreliable, or temporarily unreachable

#### Offline kiosks

If a kiosk is offline, it should continue using its last known valid configuration.

The kiosk should retry update checks over multiple days. The exact number should be defined and protected against manipulation. If it cannot reach the server for a defined threshold, for example three days, it should enter an offline or maintenance mode and clearly display that it is currently inactive.

This is important because CLN uses a subscription model. A kiosk should not continue operating indefinitely if it cannot verify its current state or account status.

#### Unreliable communication

The responses from the server should be validated. The kiosk should verify:

- HTTP status code
- config version
- config hash/checksum
- required config fields
- expected kiosk/location identity

If the response is incomplete, corrupted, or does not match the expected hash, the kiosk should reject it and continue using the previous valid config. Ideally, a crash or bug reporting system would already be in place on the Pi to track this problem.

#### Temporarily unreachable kiosks

With a pull-based design, temporary reachability is less of a problem. The server does not need to reach into the kiosk network. The kiosk simply checks again later when it has connectivity.

The server can track `last_seen_at` and last successful update time for operational monitoring. If needed, the last installed config version can be reported through a separate telemetry/status call.

### 1.7 Push vs. pull trade-offs for field-deployed kiosks

Pull is the preferred approach for field-deployed kiosks.

With pull, the kiosk initiates the connection to the server. This works well for kiosks deployed in libraries, community spaces, and other customer networks where the kiosk may sit behind NAT, firewalls, or restricted network policies.

Pull has several advantages:

- no inbound ports need to be opened on the customer network
- no permanent VPN is required
- the kiosk decides when it is online and when updates are safe to apply
- offline kiosks naturally recover by polling again later
- the system is simpler to operate and debug
- the security surface is smaller

Push would require the server to reach the kiosk directly, maintain a permanent tunnel/VPN/WebSocket-style connection, or keep track of a reachable address for the kiosk. This can be done, but it increases operational complexity and security responsibility. It may require firewall changes, open inbound ports, or a persistent remote access channel into the customer network.

The best choice depends on the overall architecture. If there is already a push mechanism in place, I would use it, but that would change some of the cases described here.

### 1.8 Operational risks and failure modes considered

#### Network interruption or offline kiosk

A kiosk may lose network connectivity temporarily or for multiple days. The kiosk should continue running with its last known valid configuration for a limited grace period, while retrying its pull requests on the configured schedule.

If the kiosk cannot reach the server for a defined threshold, for example three days, it should enter offline or maintenance mode and clearly display that it is currently inactive. This prevents a kiosk from running indefinitely without verifying its current operational and commercial status.

#### Operator payment or subscription status

The operator's payment or subscription status should be checked regularly as part of the session flow. Since the commercial relationship is modeled at operator level, payment problems affect all kiosks belonging to that operator.

If the backend reports that the operator is no longer in good standing, or if the kiosk cannot verify the status for too long, the kiosk should switch to maintenance mode and display a message instructing the operator to contact CLN support.

#### CLN server not reachable

CLN should have highly available cloud infrastructure or documented fallback endpoints if the primary server is unreachable.

#### Incomplete or corrupted update responses

The kiosk should treat every update response as untrusted until it is validated. Before applying a new config, it should verify:

- HTTP status code
- config version
- config hash/checksum
- required config fields
- expected kiosk/location identity

If the response is incomplete, corrupted, or the hash does not match the config payload, the kiosk must reject the update and continue using the previous valid configuration.

#### Config or software inconsistency

Updates can fail halfway, contain invalid data, or be inconsistent with local state. To reduce this risk, updates should be applied atomically.

The kiosk should validate the new config, verify the hash, write it to a temporary file, and then replace the active `config.json` via atomic rename. With this approach, the previous active config remains in place unless the new file has been fully written and renamed successfully.

For production, a multi-version rollback strategy could be added. For this prototype, validation plus atomic replacement is enough to avoid partially written config files.

#### Hardware and software faults

Hardware and software faults should be tracked locally and sent to the server once connectivity is available again. This allows CLN to observe patterns over time and detect early signs of failure, for example recurring locker controller errors, disk write problems, or repeated update failures.

If connectivity is unavailable, fault logs should be persisted locally and uploaded during the next successful connection, or be available for the operator to download via USB stick and send to CLN.

#### Manipulation or device impersonation

A plain session token stored on an unencrypted SD card could be copied. To reduce this risk, production devices should use a hardware-backed secret stored in a TPM, secure element, or comparable hardware module. Full-disk encryption on the SD card would further reduce exposure.

This hardware secret should be required for token generation or token validation. If the hardware module is missing, fails integrity checks, or cannot produce the expected secret-derived proof, the kiosk should enter offline or maintenance mode and stop normal operation.

### 1.9 Assumptions

The design assumes the following:

1. Kiosk authentication and identity can both be protected by a hardware-backed secret, making them difficult for a customer to copy or manipulate.
2. Kiosks are expected to connect to the server at least every two days under normal field conditions.
3. A three-day threshold before maintenance mode is acceptable for the business model, but this value should be configurable.
4. Server-to-kiosk push is not required for the prototype.
5. The touchscreen UI can either reload the updated config safely or tolerate the config file being replaced atomically.
6. Operators can accept config changes being applied overnight so users are not disturbed. If real-time updates are required, the system would need a different setup. A simple intermediate solution would be an update action on the kiosk that an operator can trigger manually; this would call the updates endpoint immediately.
7. All kiosks of one operator use the same general config structure for now, but location-specific values should still be generated per kiosk or per location. This keeps the returned `locationId` aligned with the local `locationCode` while allowing kiosk-specific config later, for example if an operator has kiosks in different countries with different languages.

---

## 2. Proposed Server API

The API should support a pull-based update flow. The kiosk first asks the update service whether anything relevant has changed. If a config update is available, it then fetches the config payload.

### 2.1 Endpoint paths and methods

#### Check available updates

```http
GET /api/v1/updates
```

Purpose: Returns the current available update versions for this kiosk. For the prototype, this can focus on config updates only. In the future, the same endpoint could also report other update types, such as firmware or UI bundle versions.

Example response:

```json
{
  "updates": {
    "config": {
      "latestVersion": 18
    },
    "firmware": {
      "latestVersion": "1.2.0"
    }
  }
}
```

#### Fetch kiosk config

```http
GET /api/v1/configs/latest
```

Purpose: Returns the latest config envelope. The kiosk only calls this endpoint after the `/updates` endpoint reports a newer config version than the locally installed one.

For the prototype, the kiosk uses both endpoints: `/updates` for the lightweight version check and `/configs/latest` for the full config payload. The same `/updates` endpoint could later also report other update types.

### 2.2 Required request headers and parameters

Example request:

```http
GET /api/v1/updates HTTP/1.1
Authorization: Bearer <session-jwt>
Accept: application/json
```

If a newer config is available, the kiosk then fetches the config:

```http
GET /api/v1/configs/latest HTTP/1.1
Authorization: Bearer <session-jwt>
Accept: application/json
```

Required:

- `Authorization: Bearer <session-jwt>` for authentication
- `Accept: application/json`

### 2.3 Authentication approach

The kiosk uses an operator-scoped JWT session token. The token is mapped server-side to one operator.

The JWT should contain an `operator_id` claim. On every request, the backend validates the JWT signature, checks its expiry, and reads the `operator_id` claim. This tells the backend which operator is making the request without requiring an extra operator ID in the URL or request body.

The underlying secret used to obtain or refresh this token should be hardware-protected in production.

### 2.4 Response status codes

Use standard HTTP status codes:

- `200 OK`: Update list or config was returned successfully.
- `400 Bad Request`: Missing or invalid request data.
- `401 Unauthorized`: Missing, expired, or invalid token.
- `404 Not Found`: Endpoint not found.
- `500 Internal Server Error`: Unexpected server-side failure.
- `503 Service Unavailable`: Temporary backend/service problem.

### 2.5 Example response when config is current

The updates endpoint returns the latest available config version:

```json
{
  "updates": {
    "config": {
      "latestVersion": 17
    }
  }
}
```

If the kiosk has local config version `17`, it does not call the config endpoint.

### 2.6 Example response when config has changed

The updates endpoint reports a newer version:

```json
{
  "updates": {
    "config": {
      "latestVersion": 18
    }
  }
}
```

The kiosk sees that version `18` is newer than its local version and then fetches the latest config:

```json
{
  "configVersion": 18,
  "configHash": "sha256:abc123def456",
  "config": {
    "organization": {
      "name": "Example Library",
      "organizationUrl": "https://example.myturn.com",
      "organizationWebsite": "example.myturn.com",
      "email": "contact@example.com",
      "logoUrl": "https://example.myturn.com/logo.png",
      "location": {
        "locationId": "5599",
        "locationName": "Main Library"
      },
      "support": {
        "email": "support@example.com",
        "website": "example.myturn.com"
      }
    },
    "language": {
      "defaultLanguage": "en",
      "defaultKeyboard": "en",
      "allowedLanguages": ["en", "is"],
      "allOurLanguages": ["sv", "en", "fr", "de", "is", "pl", "pt", "es", "no", "da", "nl-BE"]
    },
    "contact": {
      "email": "support@example.com",
      "website": "example.myturn.com"
    },
    "theme": {
      "primaryLight": "#BEDCCA",
      "primaryMedium": "#009E77",
      "primaryDark": "#28544E",
      "returnLight": "#F9DEC1",
      "returnMedium": "#E69944",
      "reservedLight": "#C9E1FF",
      "reservedMedium": "#97ADFF",
      "inUseLight": "#DEDEDE",
      "inUseMedium": "#BDBDBD",
      "selectionAddedMedium": "#B987F7"
    },
    "pages": {
      "home": { "image": "https://..." },
      "guest": { "image": "https://..." },
      "login": { "image": "https://..." },
      "signup": { "image": "https://..." },
      "resetPassword": { "image": "https://..." },
      "borrowThankyou": { "image": "https://..." },
      "returnThankyou": { "image": "https://..." },
      "needHelp": { "image": "https://..." },
      "ups": { "image": "https://..." }
    }
  }
}
```

### 2.7 How the response distinguishes required fields

The response uses an envelope around the unchanged touchscreen config schema.

- Config content is contained in `config`.
- Config version is contained in `configVersion`.
- Config integrity is contained in `configHash`.
- Operator identity is validated through the signed JWT session token and its `operator_id` claim.
- Kiosk/location identity is validated by checking that the returned config location matches the kiosk's local `locationCode`.

The `configHash` should be calculated over a canonical compact JSON representation of the `config` payload, without indentation or local formatting. In production, this canonicalization should be specified explicitly, or the hash should be calculated over the exact config bytes delivered by the server.

No cache or retry guidance is returned in the config response. The update interval should be controlled locally or through a trusted management configuration, not by arbitrary config responses. Returning retry timing could create a manipulation risk if a compromised or incorrect response tells the kiosk not to check again for a long time.

---

## 3. Review Notes

### 3.1 Intentionally Not Implemented

- Real remote backend HTTP calls. The prototype prepares backend requests but returns stubbed update and config responses.
- Production authentication, token refresh, and hardware-backed device secrets.
- Retry scheduling, backoff, cron, or a long-running service loop.
- Subscription/payment status enforcement.
- Full JSON schema validation. The prototype validates only the fields needed to demonstrate the update flow.
- Additional server-caused error cases. Modeling them would have made the prototype larger without adding much value to the main update-flow demonstration.
- Touchscreen UI reload behavior after `config.json` changes.
- Central logging, metrics, crash reporting, and offline log upload.

### 3.2 Remaining Risks

- The local state file and config file can get out of sync if the device loses power at the wrong time.
- The prototype stores only the local config version, not the last accepted config hash. If stronger local integrity checks are needed, production should persist and verify the last accepted hash as well.
- The prototype trusts the local LockerServer3 identification endpoint.
- Atomic file replacement protects against partially written config files, but there is no multi-version rollback strategy.
- Without deeper knowledge of the complete architecture, there may be security risks at the transport layer or if the operator has access to the Raspberry Pi hardware.
- The CLN server could become unavailable.
- If users can access the touchscreen during updates, the UI may enter an inconsistent state. Therefor production environment should include a safe reload or maintenance-mode mechanism.

### 3.4 Next Steps Before Production

The Go module is set to `go 1.24.1` because the exercise states that this is the Go version available on the Raspberry Pi.

For deployment, the Raspberry Pi does not need to compile the project. A Linux ARM64 binary can be built elsewhere and copied to the device. In that deployment model, the Go version installed on the Pi is not relevant at runtime. Before production, I would build the binary with a current supported Go toolchain, verify Linux ARM64 compatibility, and deploy only the executable.

Other steps:
- Replace the stubbed backend responses with an HTTPS client that uses the proposed CLN API.
- Remove the `mockKioskIdentity()` helper.
- Add production authentication using a device-specific secret or hardware-backed proof.
- Add retry/backoff behavior and clear handling for offline grace periods.
- Strengthen config validation.
- Add proper update system 
- Integrate with systemd or cron on the Raspberry Pi.
- Write tests and set up a CI/CD pipeline.

### 3.5 If Starting Over with the Same Time Box

Nothing, everything worked out as expected.
