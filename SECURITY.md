# Security Policy

## Reporting a vulnerability

Please **do not** open a public issue for security problems.

Report it privately through GitHub instead:

1. Open the repository's **Security** tab.
2. Click **Report a vulnerability**.
3. Describe the issue, how to reproduce it, and what impact it has.

You'll get a response as soon as possible, usually within a few days. Once the issue is
confirmed, a fix will be prepared and you'll be credited in the advisory unless you'd
prefer not to be.

## Supported versions

Only the latest release is supported with security fixes.

## Threat model

Wharfdrop is designed for devices you own on a network you mostly trust, such as home Wi-Fi.

**In scope**

- Another device on the same network reading or modifying transfers (prevented by TLS 1.3
  with pinned certificates).
- An active man-in-the-middle during pairing (detected by the 6-digit code differing on
  the two screens, provided users compare it). The code mixes both fingerprints with a
  random nonce from each side, exchanged commit-then-reveal (protocol `wharfdrop-sas-v2`),
  so an attacker who knows both fingerprints cannot grind keys to make the codes match:
  each attempt succeeds one time in a million and shows a pairing prompt. Repeated
  pairing prompts you did not start are a sign of an attack; deny them.
- A paired device reading outside a folder that was shared with it (paths are confined to
  the share root).
- Other local processes or web pages driving the daemon (the loopback API needs a random
  per-install token).

- A tampered or substituted update (updates must carry a valid Ed25519 signature from the
  release key and match the signed checksum).

- Reading or faking phone-link traffic without the QR code. Every request, response and file
  chunk is sealed with XChaCha20-Poly1305 using a 256-bit key that only travels inside the QR
  code (in the URL fragment, which browsers never send). Messages are bound to their purpose,
  upload and position, requests carry a timestamp and are refused if replayed, download links
  work once, and repeated failures from one address are rate-limited. A disconnected phone's key is
  revoked at once. The "link closed" notice it gets is sealed with its own key, so it
  cannot be read or forged by others.

**Out of scope**

- A paired device that is itself compromised. Pairing means trust: a paired device can send
  you files and read what you shared with it.
- Malware on the same machine running as your user. It can read the private key and token.
- Users who accept a pairing without comparing the code.
- Denial of service from devices on the same LAN.
- Active tampering on the local network while a phone first loads the phone page. The page is
  served over plain HTTP (phone browsers offer no usable alternative without an app), so an
  attacker who can rewrite your home network's traffic at that moment could alter it. Use the
  phone link on networks you trust, and close it when you are done.
- Anyone who sees or photographs the QR code while the phone link is open.
- Cloudflare, for internet links. It serves the phone page over HTTPS and relays the traffic. It
  never receives the key (that sits after `#` in the link, which browsers do not send), so it sees
  only ciphertext, but like any host it could in principle alter the page's JavaScript while
  serving it. Anyone the link is forwarded to can also connect until it closes.
- Theft of the release signing key itself (held by the maintainer and as a GitHub Actions secret).
