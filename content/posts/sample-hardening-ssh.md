---
title: "Sample: A first pass at hardening SSH"
date: 2026-12-20
tags: [linux, hardening, ssh]
summary: "Sample post showing code blocks, a table, a quote and lists."
draft: true
---

*This is a sample post. Replace it with your own writing, and test any
configuration before using it on a machine you care about.*

A server reachable over SSH will receive automated login attempts. A few
settings remove most of what those attempts rely on.

## Before you change anything

- Keep your current session open until a *new* login works.
- Make sure you have console or out-of-band access.
- Confirm key-based login works before disabling passwords.

> Verify the change from a second terminal. A syntax check tells you the file
> parses, not that you can still get in.

## Server settings

Put overrides in a drop-in file such as
`/etc/ssh/sshd_config.d/00-hardening.conf`. OpenSSH uses the **first** value it
reads for most options, so a file that sorts early takes precedence, provided
the main configuration includes that directory.

```text
PasswordAuthentication no
KbdInteractiveAuthentication no
PermitRootLogin no
MaxAuthTries 3
X11Forwarding no
```

Check the syntax, inspect the effective settings, then reload:

```bash
sudo sshd -t
sudo sshd -T | grep -Ei 'passwordauthentication|permitrootlogin'
sudo systemctl reload ssh   # the unit is called "sshd" on some distributions
```

## What each setting does

| Setting                  | Value | What it reduces                    |
|:-------------------------|:-----:|-----------------------------------:|
| `PasswordAuthentication` | `no`  | Password guessing and reuse        |
| `PermitRootLogin`        | `no`  | Direct attacks on the root account |
| `MaxAuthTries`           | `3`   | Attempts per connection            |
| `X11Forwarding`          | `no`  | Unneeded forwarding surface        |

## Then keep watching

1. Apply security updates promptly.
2. Review authentication logs for successful logins you do not recognise.
3. Remove keys that belong to people or machines that no longer need access.

A short script can count failed password attempts by source address:

```python
import re
import sys
from collections import Counter

FAILED = re.compile(r"Failed password for .* from (\S+) port \d+")

counts = Counter(m.group(1) for line in sys.stdin if (m := FAILED.search(line)))
for address, total in counts.most_common(10):
    print(f"{total:6d}  {address}")
```

See also the [sample note on passphrases](/posts/sample-passphrases/).
