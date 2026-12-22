# Optional Homebrew Cask Tap (Zero-Cost)

You can let Mac users install **MacSpace** with a single command (`brew install --cask vishalhasgithub/macspace/macspace`) at **\$0 cost** using a public GitHub tap repository (`homebrew-macspace`) pointing directly to your GitHub Releases DMG.

## Cask Template (`Casks/macspace.rb`)

```ruby
cask "macspace" do
  version "1.0.2"
  sha256 "REPLACE_WITH_SHA256_FROM_SHA256SUMS_TXT"

  url "https://github.com/vishalHasGithub/MacSpace/releases/download/v#{version}/MacSpace-#{version}-universal.dmg"
  name "MacSpace"
  desc "Offline, privacy-first macOS storage analyzer and safe cleaner"
  homepage "https://github.com/vishalHasGithub/MacSpace"

  depends_on macos: ">= :ventura"

  app "MacSpace.app"

  zap trash: [
    "~/Library/Application Support/MacSpace",
  ]
end
```

## Steps to Publish (\$0)

1. Create a public GitHub repo named `homebrew-macspace`.
2. Add `Casks/macspace.rb` with the exact `sha256` from the release's `SHA256SUMS.txt`.
3. Users install via:
   ```bash
   brew tap vishalHasGithub/macspace
   brew install --cask macspace
   ```
   *(Because MacSpace is ad-hoc signed without a paid Developer ID, Homebrew users still approve first launch in **System Settings → Privacy & Security → Open Anyway**.)*
