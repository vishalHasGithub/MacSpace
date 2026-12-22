# Zero-Cost Distribution Guide (GitHub Releases)

MacSpace is distributed **100% free** via GitHub Releases — no paid Apple Developer Program (\$99/year), no cloud hosting, no servers, and no subscriptions.

## 1. Local Build & Checksum

```bash
sh build/package_macos.sh
```

This creates:
- `build/bin/MacSpace.app` (ad-hoc signed standalone macOS app, `arm64`, macOS 13+)
- `build/bin/MacSpace-1.0.0-arm64.dmg` (drag-and-drop installer)
- `build/bin/SHA256SUMS.txt` (SHA-256 verification digest)

## 2. Publishing a GitHub Release (\$0)

1. Push your repository to a public GitHub repository.
2. Create and push a version tag (e.g. `git tag v1.0.0 && git push origin v1.0.0`).
   - Optionally, the included [release.yml](../.github/workflows/release.yml) automatically runs `go vet`, `go test -race`, builds both `arm64` and `amd64` binaries, combines them into a **Universal** `MacSpace.app` + `.dmg`, writes `SHA256SUMS.txt`, and attaches everything to the GitHub Release (free on public repos).
   - Or upload `build/bin/MacSpace-1.0.0-arm64.dmg` and `build/bin/SHA256SUMS.txt` manually on GitHub → **Releases → Draft a new release**.

## 3. End-User Install & Integrity Verification

Because MacSpace avoids the paid Apple Developer ID certificate, macOS Gatekeeper shows an **"Apple could not verify MacSpace"** / **"Unidentified Developer"** prompt on first launch:

1. Download `MacSpace-<version>-*.dmg` and `SHA256SUMS.txt` from the official GitHub Release.
2. *(Optional)* Verify integrity in Terminal:
   ```bash
   shasum -a 256 -c SHA256SUMS.txt
   ```
3. Open the `.dmg` and drag **MacSpace.app** to **Applications**.
4. Try launching **MacSpace** once; when macOS blocks it, open **System Settings → Privacy & Security**, scroll down, and click **Open Anyway** next to MacSpace.
   *(Do not disable Gatekeeper globally.)*

## 4. Building From Source (Zero Trust Option)

Anyone can inspect the code and build locally with only Go + Xcode Command Line Tools (no Node.js required):

```bash
go vet ./...
go test -race ./...
sh build/package_macos.sh
```

## 5. Uninstall

1. Quit **MacSpace**.
2. Drag `/Applications/MacSpace.app` to Trash.
3. *(Optional)* Remove local preferences, custom categories, and SQLite history:
   `~/Library/Application Support/MacSpace`
