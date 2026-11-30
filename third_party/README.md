# UniFi SDK

This fork builds against the copy of `github.com/ubiquiti-community/go-unifi` in `go-unifi/`. Its source is [v1.43.2, commit 672280e](https://github.com/ubiquiti-community/go-unifi/tree/672280eed41292d0c917fc0383393a8d607a6456). The SDK's license is in [go-unifi/LICENSE](go-unifi/LICENSE).

The local encoder includes the static IPv4 address, netmask and gateway in WAN requests. For site-to-site VPNs it sends the local selection mode and the network IDs or CIDRs for that mode. The provider reads this module through the root `go.mod`.

From the repository root, run the SDK tests, provider tests and build with Go 1.26 or later.

```sh
go -C third_party/go-unifi test ./unifi
go test ./...
go build -o ./terraform-provider-unifi .
```
