# Verify Koçngar releases

Use [Cosign v3.1.7](https://github.com/sigstore/cosign/releases/tag/v3.1.7)
and Bash. Choose the exact tag from [GitHub Releases](https://github.com/habehabekalkanlari/Kocngar/releases).
These checks require the GitHub Actions OIDC identity of the release workflow
for that tag. Older releases without signatures cannot pass them.

```bash
set -euo pipefail
read -rp 'Release tag (including v): ' tag
identity="https://github.com/habehabekalkanlari/Kocngar/.github/workflows/release.yml@refs/tags/$tag"
issuer=https://token.actions.githubusercontent.com
```

## Binaries and offline image archive

In an empty directory, choose the exact asset filename for your platform.
The workflow signs `SHA256SUMS` after adding the compressed Docker archive.
Verify the signature before checking the selected file with GNU `sha256sum`.

```bash
asset=kocngar-linux-amd64
# For an offline Docker installation, use this instead:
# asset=kocngar-image-linux-amd64.tar.gz
base="https://github.com/habehabekalkanlari/Kocngar/releases/download/$tag"
for file in SHA256SUMS SHA256SUMS.sigstore.json "$asset"; do
  curl -fLsS "$base/$file" -o "$file"
done
cosign verify-blob --bundle SHA256SUMS.sigstore.json \
  --certificate-identity "$identity" --certificate-oidc-issuer "$issuer" SHA256SUMS
awk -v file="$asset" '$2 == file' SHA256SUMS | sha256sum --check --strict
```

Require `OK` for the chosen file. For an offline host, transfer the archive
and convey the verified archive checksum separately over a trusted channel.
On the offline host, check the transferred bytes before loading:

```bash
read -rp 'Verified archive SHA-256: ' expected
[[ "$expected" =~ ^[0-9a-f]{64}$ ]] &&
  printf '%s  kocngar-image-linux-amd64.tar.gz\n' "$expected" | sha256sum --check --strict &&
  docker load -i kocngar-image-linux-amd64.tar.gz
```

## Registry image

Use the `sha256:…` digest from **Signed image** in the same release notes.
This identifies the registry manifest, which has a different hash from the
compressed archive. Verify and pull the same immutable reference:

```bash
read -rp 'Image digest (including sha256:): ' digest
image="ghcr.io/habehabekalkanlari/kocngar@$digest"
[[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]] &&
  cosign verify --certificate-identity "$identity" --certificate-oidc-issuer "$issuer" "$image" &&
  docker pull "$image"
```
